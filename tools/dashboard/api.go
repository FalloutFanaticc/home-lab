// Read-only API clients for the homelab dashboard.
//
// Proxmox VE: HTTPS API with a privilege-separated PVEAuditor token
// (dashboard@pve!monitor). Only GET endpoints are used.
// Kubernetes: HTTPS API with a ServiceAccount bearer token whose
// ClusterRole allows get/list/watch on nodes/pods/events/deployments
// and Flux CRs — deliberately no Secrets access and no write verbs.
//
// Both clients try their configured base URLs in order (failover
// between cluster members) and return the first successful response.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// ---------- shared ----------

func httpClientWithCA(caFile string, timeout time.Duration) (*http.Client, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read CA %s: %w", caFile, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("no certificates parsed from %s", caFile)
		}
		tlsCfg.RootCAs = pool
	}
	return &http.Client{Timeout: timeout, Transport: &http.Transport{TLSClientConfig: tlsCfg}}, nil
}

func doGet(c *http.Client, url string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	return body, nil
}

type failover struct {
	bases   []string
	headers map[string]string
	client  *http.Client
}

func (f failover) get(path string) ([]byte, error) {
	var lastErr error
	for _, b := range f.bases {
		body, err := doGet(f.client, b+path, f.headers)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// ---------- Proxmox VE ----------

type PVENode struct {
	Name   string
	Status string
	CPU    float64 // 0..1 fraction of maxcpu
	Mem    int64
	MaxMem int64
	Disk   int64
	MaxDisk int64
	Uptime int64
}

type PVEResource struct {
	ID     string
	Type   string // qemu | lxc | node | storage
	Node   string
	Name   string
	Status string
}

type PVEStorage struct {
	Node string
	Name string
	Type string
	UsedFraction float64
	Total int64
}

type PVETask struct {
	Status  string
	Type    string
	Node    string
	User    string
	Start   int64
}

type PVERRD struct {
	NetIn  []float64 // bytes/s samples (hourly, ascending)
	NetOut []float64
	CPU    []float64 // fraction samples
}

type PVEData struct {
	Quorate   bool
	NodeCount int
	Nodes     []PVENode
	Guests    []PVEResource
	Storages  []PVEStorage
	RRD       map[string]PVERRD // by node name
	BadTasks  []PVETask
}

type pveClient struct{ fo failover }

func newPVEClient(bases []string, token string, caFile string) (*pveClient, error) {
	// token file/header value is the full "user@realm!tokenid=secret".
	hc, err := httpClientWithCA(caFile, 8*time.Second)
	if err != nil {
		return nil, err
	}
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "PVEAPIToken=" + token
	}
	bs := make([]string, len(bases))
	for i, b := range bases {
		bs[i] = strings.TrimRight(b, "/") + "/api2/json"
	}
	return &pveClient{failover{bases: bs, headers: h, client: hc}}, nil
}

type pveUnwrap struct {
	Data json.RawMessage `json:"data"`
}

func (c *pveClient) getJSON(path string, v any) error {
	body, err := c.fo.get(path)
	if err != nil {
		return err
	}
	var env pveUnwrap
	if err := json.Unmarshal(body, &env); err != nil {
		return err
	}
	return json.Unmarshal(env.Data, v)
}

func (c *pveClient) Fetch() (*PVEData, error) {
	d := &PVEData{RRD: map[string]PVERRD{}}
	// cluster status (quorum)
	var cstatus []struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		Quorate  int    `json:"quorate"`
		Nodes    int    `json:"nodes"`
	}
	if err := c.getJSON("/cluster/status", &cstatus); err != nil {
		return nil, fmt.Errorf("pve cluster/status: %w", err)
	}
	for _, e := range cstatus {
		if e.Type == "cluster" {
			d.Quorate = e.Quorate == 1
			d.NodeCount = e.Nodes
		}
	}
	// nodes
	var nodes []struct {
		Node    string  `json:"node"`
		Status  string  `json:"status"`
		CPU     float64 `json:"cpu"`
		Mem     int64   `json:"mem"`
		MaxMem  int64   `json:"maxmem"`
		Disk    int64   `json:"disk"`
		MaxDisk int64   `json:"maxdisk"`
		Uptime  int64   `json:"uptime"`
	}
	if err := c.getJSON("/nodes", &nodes); err != nil {
		return nil, fmt.Errorf("pve nodes: %w", err)
	}
	for _, n := range nodes {
		d.Nodes = append(d.Nodes, PVENode{Name: n.Node, Status: n.Status, CPU: n.CPU, Mem: n.Mem, MaxMem: n.MaxMem, Disk: n.Disk, MaxDisk: n.MaxDisk, Uptime: n.Uptime})
	}
	sort.Slice(d.Nodes, func(i, j int) bool { return d.Nodes[i].Name < d.Nodes[j].Name })
	// cluster resources (guests; filter later at render)
	var res []struct {
		ID     string `json:"id"`
		Type   string `json:"type"`
		Node   string `json:"node"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := c.getJSON("/cluster/resources", &res); err == nil {
		for _, r := range res {
			if r.Type == "qemu" || r.Type == "lxc" {
				d.Guests = append(d.Guests, PVEResource{ID: r.ID, Type: r.Type, Node: r.Node, Name: r.Name, Status: r.Status})
			}
		}
	}
	// per-node storage + RRD (best effort)
	for _, n := range d.Nodes {
		var sl []struct {
			Storage      string  `json:"storage"`
			Type         string  `json:"type"`
			Total        int64   `json:"total"`
			UsedFraction float64 `json:"used_fraction"`
		}
		if err := c.getJSON("/nodes/"+n.Name+"/storage", &sl); err == nil {
			for _, s := range sl {
				d.Storages = append(d.Storages, PVEStorage{Node: n.Name, Name: s.Storage, Type: s.Type, Total: s.Total, UsedFraction: s.UsedFraction})
			}
		}
		var rrd []struct {
			CPU    float64 `json:"cpu"`
			NetIn  float64 `json:"netin"`
			NetOut float64 `json:"netout"`
		}
		if err := c.getJSON("/nodes/"+n.Name+"/rrddata?timeframe=hour&cf=AVERAGE", &rrd); err == nil {
			var rr PVERRD
			for _, p := range rrd {
				rr.CPU = append(rr.CPU, p.CPU)
				rr.NetIn = append(rr.NetIn, p.NetIn)
				rr.NetOut = append(rr.NetOut, p.NetOut)
			}
			d.RRD[n.Name] = rr
		}
	}
	// recent tasks (best effort)
	var tasks []struct {
		Status    string `json:"status"`
		Type      string `json:"type"`
		Node      string `json:"node"`
		User      string `json:"user"`
		Starttime int64  `json:"starttime"`
	}
	if err := c.getJSON("/cluster/tasks", &tasks); err == nil {
		for _, t := range tasks {
			if t.Status != "OK" {
				d.BadTasks = append(d.BadTasks, PVETask{Status: t.Status, Type: t.Type, Node: t.Node, User: t.User, Start: t.Starttime})
			}
			if len(d.BadTasks) >= 8 {
				break
			}
		}
	}
	return d, nil
}

// ---------- Kubernetes ----------

type K8sNode struct {
	Name  string
	Ready bool
	Etcd  bool
}

type K8sBadPod struct {
	Namespace string
	Name      string
	Phase     string
	Reason    string
	Restarts  int32
}

type K8sDeploy struct {
	Namespace string
	Name      string
	Ready     int32
	Desired   int32
}

type K8sEvent struct {
	Namespace string
	Reason    string
	Object    string
	Message   string
	Last      time.Time
}

type FluxObj struct {
	Kind      string // Kustomization | HelmRelease
	Namespace string
	Name      string
	Ready     string // True/False/Unknown
	Revision  string
}

type K8sData struct {
	Nodes           []K8sNode
	BadPods         []K8sBadPod
	PodTotal        int
	DeployStale     []K8sDeploy
	DeployTotal     int
	WarningEvents   []K8sEvent
	FluxKustom      []FluxObj
	FluxHelm        []FluxObj
}

type k8sClient struct{ fo failover }

func newK8sClient(bases []string, token string, caFile string) (*k8sClient, error) {
	hc, err := httpClientWithCA(caFile, 8*time.Second)
	if err != nil {
		return nil, err
	}
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "Bearer " + token
	}
	bs := make([]string, len(bases))
	for i, b := range bases {
		bs[i] = strings.TrimRight(b, "/")
	}
	return &k8sClient{failover{bases: bs, headers: h, client: hc}}, nil
}

func (c *k8sClient) getJSON(path string, v any) error {
	body, err := c.fo.get(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

func (c *k8sClient) Fetch() (*K8sData, error) {
	d := &K8sData{}
	// nodes
	var nodeList struct {
		Items []struct {
			Metadata struct {
				Name   string            `json:"name"`
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
			Status struct {
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := c.getJSON("/api/v1/nodes", &nodeList); err != nil {
		return nil, fmt.Errorf("k8s nodes: %w", err)
	}
	for _, n := range nodeList.Items {
		kn := K8sNode{Name: n.Metadata.Name}
		if _, ok := n.Metadata.Labels["node-role.kubernetes.io/etcd"]; ok {
			kn.Etcd = true
		}
		for _, cond := range n.Status.Conditions {
			if cond.Type == "Ready" && cond.Status == "True" {
				kn.Ready = true
			}
		}
		d.Nodes = append(d.Nodes, kn)
	}
	sort.Slice(d.Nodes, func(i, j int) bool { return d.Nodes[i].Name < d.Nodes[j].Name })

	// pods (all namespaces)
	var podList struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			} `json:"metadata"`
			Status struct {
				Phase                  string `json:"phase"`
				ContainerStatuses      []struct {
					RestartCount int32 `json:"restartCount"`
					State        struct {
						Waiting *struct {
							Reason string `json:"reason"`
						} `json:"waiting"`
					} `json:"state"`
				} `json:"containerStatuses"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := c.getJSON("/api/v1/pods", &podList); err == nil {
		d.PodTotal = len(podList.Items)
		for _, p := range podList.Items {
			reason := ""
			var restarts int32
			for _, cs := range p.Status.ContainerStatuses {
				restarts += cs.RestartCount
				if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
					reason = cs.State.Waiting.Reason
				}
			}
			phase := p.Status.Phase
			bad := phase != "Running" && phase != "Succeeded"
			if reason == "CrashLoopBackOff" || reason == "ImagePullBackOff" || reason == "ErrImagePull" {
				bad = true
			}
			if bad {
				d.BadPods = append(d.BadPods, K8sBadPod{Namespace: p.Metadata.Namespace, Name: p.Metadata.Name, Phase: phase, Reason: reason, Restarts: restarts})
			}
		}
	}
	// deployments
	var depList struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Replicas *int32 `json:"replicas"`
			} `json:"spec"`
			Status struct {
				ReadyReplicas int32 `json:"readyReplicas"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := c.getJSON("/apis/apps/v1/deployments", &depList); err == nil {
		d.DeployTotal = len(depList.Items)
		for _, dep := range depList.Items {
			desired := int32(1)
			if dep.Spec.Replicas != nil {
				desired = *dep.Spec.Replicas
			}
			if dep.Status.ReadyReplicas < desired {
				d.DeployStale = append(d.DeployStale, K8sDeploy{Namespace: dep.Metadata.Namespace, Name: dep.Metadata.Name, Ready: dep.Status.ReadyReplicas, Desired: desired})
			}
		}
	}
	// warning events (core Events; filter client-side for robustness)
	var evList struct {
		Items []struct {
			Type    string `json:"type"`
			Reason  string `json:"reason"`
			Message string `json:"message"`
			InvolvedObject struct {
				Kind      string `json:"kind"`
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"involvedObject"`
			LastTS    string `json:"lastTimestamp"`
			EventTime string `json:"eventTime"`
		} `json:"items"`
	}
	if err := c.getJSON("/api/v1/events?limit=200", &evList); err == nil {
		for _, e := range evList.Items {
			if e.Type != "Warning" {
				continue
			}
			ts := e.LastTS
			if ts == "" {
				ts = e.EventTime
			}
			t, _ := time.Parse(time.RFC3339, ts)
			obj := e.InvolvedObject.Name
			if e.InvolvedObject.Kind != "" && obj != "" {
				obj = strings.ToLower(e.InvolvedObject.Kind) + "/" + obj
			}
			ns := e.InvolvedObject.Namespace
			if ns == "" {
				ns = "?"
			}
			d.WarningEvents = append(d.WarningEvents, K8sEvent{Namespace: ns, Reason: e.Reason, Object: obj, Message: e.Message, Last: t})
		}
		sort.Slice(d.WarningEvents, func(i, j int) bool { return d.WarningEvents[i].Last.After(d.WarningEvents[j].Last) })
	}
	// Flux kustomizations + helmreleases
	type fluxList struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
				Name      string `json:"name"`
			} `json:"metadata"`
			Status struct {
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
				LastAppliedRevision string `json:"lastAppliedRevision"`
			} `json:"status"`
		} `json:"items"`
	}
	readyOf := func(conds []struct {
		Type   string `json:"type"`
		Status string `json:"status"`
	}) string {
		for _, c := range conds {
			if c.Type == "Ready" {
				return c.Status
			}
		}
		return "Unknown"
	}
	var ks fluxList
	if err := c.getJSON("/apis/kustomize.toolkit.fluxcd.io/v1/namespaces/flux-system/kustomizations", &ks); err == nil {
		for _, it := range ks.Items {
			d.FluxKustom = append(d.FluxKustom, FluxObj{Kind: "Kustomization", Namespace: it.Metadata.Namespace, Name: it.Metadata.Name, Ready: readyOf(it.Status.Conditions), Revision: shortRev(it.Status.LastAppliedRevision)})
		}
	}
	var hr fluxList
	if err := c.getJSON("/apis/helm.toolkit.fluxcd.io/v2/helmreleases", &hr); err == nil {
		for _, it := range hr.Items {
			d.FluxHelm = append(d.FluxHelm, FluxObj{Kind: "HelmRelease", Namespace: it.Metadata.Namespace, Name: it.Metadata.Name, Ready: readyOf(it.Status.Conditions), Revision: shortRev(it.Status.LastAppliedRevision)})
		}
	}
	sort.Slice(d.FluxKustom, func(i, j int) bool { return d.FluxKustom[i].Name < d.FluxKustom[j].Name })
	sort.Slice(d.FluxHelm, func(i, j int) bool { return d.FluxHelm[i].Namespace+"/"+d.FluxHelm[i].Name < d.FluxHelm[j].Namespace+"/"+d.FluxHelm[j].Name })
	return d, nil
}

func shortRev(rev string) string {
	// "main@sha1:abcdef..." -> "abcdef"
	if i := strings.Index(rev, "sha1:"); i >= 0 {
		s := rev[i+5:]
		if len(s) > 7 {
			return s[:7]
		}
		return s
	}
	return rev
}

// ---------- local journal (best effort) ----------

func journalErrors(n int) []string {
	cmd := exec.Command("journalctl", "-p", "err", "-n", fmt.Sprint(n*2), "--no-pager", "-o", "short-iso")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var lines []string
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "--") {
			continue
		}
		lines = append(lines, l)
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

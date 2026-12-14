package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func muxServer(t *testing.T, routes map[string]string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	for path, body := range routes {
		body := body
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, body)
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestPVEFetch(t *testing.T) {
	srv := muxServer(t, map[string]string{
		"/api2/json/cluster/status": `{"data":[{"type":"cluster","name":"pool","quorate":1,"nodes":3},{"type":"node","name":"pve"}]}`,
		"/api2/json/nodes":          `{"data":[{"node":"pve","status":"online","cpu":0.5,"mem":1073741824,"maxmem":2147483648,"disk":10737418240,"maxdisk":107374182400,"uptime":90061},{"node":"grayson","status":"online","cpu":0.1,"mem":536870912,"maxmem":2147483648,"disk":1,"maxdisk":107374182400,"uptime":120}]}`,
		"/api2/json/cluster/resources": `{"data":[
			{"id":"qemu/101","type":"qemu","node":"pve","name":"vm-a","status":"running"},
			{"id":"lxc/102","type":"lxc","node":"pve","name":"ct-b","status":"stopped"},
			{"id":"node/pve","type":"node","node":"pve","status":"online"}]}`,
		"/api2/json/nodes/pve/storage":    `{"data":[{"storage":"local-lvm","type":"lvmthin","total":160000000000,"used_fraction":0.42}]}`,
		"/api2/json/nodes/grayson/storage": `{"data":[]}`,
		"/api2/json/nodes/pve/rrddata":    `{"data":[{"cpu":0.2,"netin":1000,"netout":2000},{"cpu":0.4,"netin":3000,"netout":1000}]}`,
		"/api2/json/nodes/grayson/rrddata": `{"data":[]}`,
		"/api2/json/cluster/tasks": `{"data":[
			{"status":"OK","type":"qmstart","node":"pve","user":"root@pam","starttime":100},
			{"status":"exit code 1","type":"vzrestore","node":"pve","user":"root@pam","starttime":200}]}`,
	})
	c, err := newPVEClient([]string{srv.URL}, "dashboard@pve!monitor=secret", "")
	if err != nil {
		t.Fatal(err)
	}
	d, err := c.Fetch()
	if err != nil {
		t.Fatal(err)
	}
	if !d.Quorate || d.NodeCount != 3 {
		t.Fatalf("quorum = %v nodes=%d", d.Quorate, d.NodeCount)
	}
	if len(d.Nodes) != 2 || d.Nodes[0].Name != "grayson" {
		t.Fatalf("nodes = %+v", d.Nodes)
	}
	if len(d.Guests) != 2 {
		t.Fatalf("guests = %+v", d.Guests)
	}
	if len(d.BadTasks) != 1 || d.BadTasks[0].Type != "vzrestore" {
		t.Fatalf("bad tasks = %+v", d.BadTasks)
	}
	if len(d.Storages) != 1 || d.Storages[0].UsedFraction != 0.42 {
		t.Fatalf("storages = %+v", d.Storages)
	}
	if len(d.RRD["pve"].NetIn) != 2 {
		t.Fatalf("rrd = %+v", d.RRD["pve"])
	}
}

func TestK8sFetch(t *testing.T) {
	srv := muxServer(t, map[string]string{
		"/api/v1/nodes": `{"items":[
			{"metadata":{"name":"control","labels":{"node-role.kubernetes.io/etcd":""}},"status":{"conditions":[{"type":"Ready","status":"True"}]}},
			{"metadata":{"name":"worker","labels":{}},"status":{"conditions":[{"type":"Ready","status":"False"}]}}]}`,
		"/api/v1/pods": `{"items":[
			{"metadata":{"namespace":"media","name":"jellyfin"},"status":{"phase":"Running","containerStatuses":[{"restartCount":2,"state":{}}]}},
			{"metadata":{"namespace":"media","name":"broken"},"status":{"phase":"Pending","containerStatuses":[{"restartCount":3,"state":{"waiting":{"reason":"CrashLoopBackOff"}}}]}}]}`,
		"/apis/apps/v1/deployments": `{"items":[
			{"metadata":{"namespace":"media","name":"jellyfin"},"spec":{"replicas":1},"status":{"readyReplicas":1}},
			{"metadata":{"namespace":"monitoring","name":"grafana"},"spec":{"replicas":2},"status":{"readyReplicas":1}}]}`,
		"/api/v1/events": `{"items":[
			{"type":"Warning","reason":"Unhealthy","message":"probe failed","involvedObject":{"kind":"Pod","name":"broken","namespace":"media"},"lastTimestamp":"2026-12-13T10:00:00Z"},
			{"type":"Normal","reason":"Pulled","message":"ok","involvedObject":{"kind":"Pod","name":"jellyfin","namespace":"media"},"lastTimestamp":"2026-12-13T10:01:00Z"}]}`,
		"/apis/kustomize.toolkit.fluxcd.io/v1/namespaces/flux-system/kustomizations": `{"items":[
			{"metadata":{"namespace":"flux-system","name":"apps"},"status":{"conditions":[{"type":"Ready","status":"True"}],"lastAppliedRevision":"main@sha1:abcdef123456"}}]}`,
		"/apis/helm.toolkit.fluxcd.io/v2/helmreleases": `{"items":[
			{"metadata":{"namespace":"media","name":"jellyfin"},"status":{"conditions":[{"type":"Ready","status":"False"}]}}]}`,
	})
	c, err := newK8sClient([]string{srv.URL}, "token", "")
	if err != nil {
		t.Fatal(err)
	}
	d, err := c.Fetch()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Nodes) != 2 || !d.Nodes[0].Etcd || !d.Nodes[0].Ready || d.Nodes[1].Ready {
		t.Fatalf("nodes = %+v", d.Nodes)
	}
	if d.PodTotal != 2 || len(d.BadPods) != 1 || d.BadPods[0].Reason != "CrashLoopBackOff" {
		t.Fatalf("pods total=%d bad=%+v", d.PodTotal, d.BadPods)
	}
	if len(d.DeployStale) != 1 || d.DeployStale[0].Name != "grafana" {
		t.Fatalf("deploy stale = %+v", d.DeployStale)
	}
	if len(d.WarningEvents) != 1 || d.WarningEvents[0].Object != "pod/broken" {
		t.Fatalf("events = %+v", d.WarningEvents)
	}
	if len(d.FluxKustom) != 1 || d.FluxKustom[0].Ready != "True" || d.FluxKustom[0].Revision != "abcdef1" {
		t.Fatalf("flux ks = %+v", d.FluxKustom)
	}
	if len(d.FluxHelm) != 1 || d.FluxHelm[0].Ready != "False" {
		t.Fatalf("flux hr = %+v", d.FluxHelm)
	}
}

func TestHelpers(t *testing.T) {
	if got := spark([]float64{0, 5, 10}, 5); len([]rune(got)) != 5 {
		t.Fatalf("spark len = %d (%q)", len([]rune(got)), got)
	}
	if !strings.Contains(bar(0.5, 8), "####") {
		t.Fatalf("bar = %s", bar(0.5, 8))
	}
	if shortRev("main@sha1:0123456789ab") != "0123456" {
		t.Fatal("shortRev")
	}
	if fmtUptime(90061) != "1d1h" {
		t.Fatalf("uptime = %s", fmtUptime(90061))
	}
}

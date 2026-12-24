#!/usr/bin/env bash
source scripts/public-lab/orb.sh
check_health() {
 vm "$hub" "systemctl --user restart rp-vps-installer; python3 - $1" <<'PY'
import os,json,socket,sys,time
for _ in range(25):
    with socket.socket(socket.AF_UNIX) as s:
        try:
            s.connect(os.environ['XDG_RUNTIME_DIR']+'/rp-vps-installer/control.sock')
            s.sendall(b'{"action":"status"}\n')
            res=json.load(s.makefile())
        except OSError:
            time.sleep(1)
            continue
    for name,report in res.get("health",{}).items():
        if res["jobs"][name]["IP"]!="192.0.2.10":
            continue
        assert report["Domain"]=="negozio.retepromo.test" and report["Expires"]
        assert report["Reachable"]==(sys.argv[1]=="up")
        if report["Reachable"]:
            assert report["Registry"] and not report["RepositoryError"]
        print(name,report)
        sys.exit(0)
    time.sleep(1)
sys.exit(1)
PY
}
trap 'vm "$node" "sudo systemctl start wg-quick@rp-node"' EXIT
vm "$node" 'sudo systemctl stop wg-quick@rp-node'
check_health down
vm "$node" 'sudo systemctl start wg-quick@rp-node'
trap - EXIT
check_health up

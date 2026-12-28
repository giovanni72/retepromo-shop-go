package shops

import (
	"slices"
	"time"
)

func (n *Network) backupHealth(resources *NodeResources, reports []BackupReport, stores []Store) {
	if resources.Box == nil || resources.Box.State != "online" {
		return
	}
	status := *resources.Box
	status.DatabaseTarget = n.recoveryDSN != ""
	status.MediaTarget = n.recoveryRoot != ""
	resources.Box = &status
	if n.account.Node != "" {
		status.Integrity = n.account.Integrity(time.Now())
	}
	p, e := n.BackupPolicy()
	if e != nil {
		status.Late = []string{"policy"}
		return
	}
	status.PolicyChecked = true
	status.Late = p.overdue(time.Now(), reports, stores, n.backupHome != "")
}

func (p BackupPolicy) overdue(now time.Time, reports []BackupReport, stores []Store, kit bool) []string {
	last := map[[2]string]time.Time{}
	for _, r := range reports {
		if r.Verified != nil {
			last[[2]string{r.Domain, r.Kind}] = *r.Verified
		}
	}
	var late []string
	expect := func(domain, kind string, minutes int) {
		age := now.Sub(last[[2]string{domain, kind}])
		if age < 0 || age > time.Duration(minutes+max(5, minutes/10))*time.Minute {
			late = append(late, domain+" / "+kind)
		}
	}
	expect("@registry", "registry", p.Registry)
	expect("@central", "database", p.Database)
	expect("@central", "media", p.CentralMedia)
	if kit {
		expect("@central", "node", 1440)
	}
	if p.Rotate {
		expect("@central", "rotation", 1440)
	}
	for _, s := range stores {
		if s.Removal != "" {
			continue
		}
		expect(s.Domain, "database", p.Database)
		expect(s.Domain, "media", p.Media)
		expect(s.Domain, "full", 1440)
	}
	slices.Sort(late)
	return late
}

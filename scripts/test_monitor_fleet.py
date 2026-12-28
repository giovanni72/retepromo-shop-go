import unittest
from unittest.mock import patch
import monitor_fleet as m


class Monitor(unittest.TestCase):
    @patch.object(m, "send")
    @patch.object(m, "agent")
    @patch.object(m, "probe")
    def test_outages(self, probe, agent, send):
        cfg = {"node":"n", "http":{x:[x] for x in ("central","gateway","remote")}}
        state = {}
        agent.return_value = dict(ConnectionLimit=20, Connections=3, FreeMiB=3000, Inventory=[])
        probe.side_effect = lambda name: (1, 50) if name != "central" else self.fail_http()
        for _ in range(2):
            alarms = m.inspect(cfg, state, 10)
            self.assertEqual(alarms, {"http/central"})
            m.update(state, "n", alarms)
        send.assert_called_once()
        probe.side_effect = None
        probe.return_value = (2, None)
        send.side_effect = OSError()
        m.update(state, "n", m.inspect(cfg, state, 20))
        self.assertTrue(state["pending"])
        send.side_effect = None
        m.update(state, "n", set())
        self.assertFalse(state["pending"])
        agent.side_effect = OSError()
        self.assertEqual(m.inspect(cfg, state, 30), {"agente"})
        agent.side_effect = None
        agent.return_value.update(Connections=18, FreeMiB=2500, Backups=[],
                                  Inventory=[dict(domain="shop", load=None)])
        cfg["vault"] = True
        probe.return_value = (2000, 7)
        self.assertTrue({"latenza/gateway","certificato/remote","disco","postgres","campione/shop",
                         "backup/shop/full","backup/shop/media","backup/@central/database",
                         "backup/@central/node","backup/@central/media"} <= m.inspect(cfg, state, 4010))

    @patch.object(m, "send")
    def test_retry_preserves_recovery(self, send):
        state = {}
        send.side_effect = OSError()
        m.update(state, "solo", {"db"})
        send.side_effect = None
        m.update(state, "solo", set())
        send.assert_called_with("solo | ALLARME db\nsolo | RIENTRO db\nAllarmi attivi: nessuno")
        self.assertNotIn("events", state)

    @patch.object(m, "agent")
    def test_backup_state(self, agent):
        cfg = {"node":"n", "http":{}, "vault":"auto"}
        box = dict(state="online", policyChecked=True, integrity=dict(status="error"),
                   late=["@central / database", "shop / media", "@central / node"])
        agent.return_value = dict(ConnectionLimit=20, Connections=3, FreeMiB=3000, Inventory=[],
                                  Resources=dict(box=box, wal=dict(error=True)),
                                  Backups=[dict(domain="shop", kind="full", finished="2026-01-01T10:00:00Z")])
        self.assertEqual(m.inspect(cfg, {}, 10), {"integrity", "backup/@central/database",
                          "backup/shop/media", "backup/@central/node", "failed/shop/full", "wal"})
        agent.return_value.update(Resources={}, Backups=[])
        self.assertEqual(m.inspect(cfg, {}, 10), set())

    @patch.dict(m.os.environ, {}, clear=True)
    def test_unconfigured_notifications_stay_pending(self):
        state = {}
        m.update(state, "isolated", {"integrity"})
        self.assertTrue(state["pending"])

    def fail_http(self):
        raise OSError()

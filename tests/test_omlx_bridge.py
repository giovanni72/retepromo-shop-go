"""No oMLX, credentials or OrbStack required."""
import json
import os
from pathlib import Path
import runpy
import select
import sys
import tempfile
import threading
import unittest
from unittest.mock import patch

bridge = runpy.run_path(str(Path(__file__).parents[1] / "scripts/orbstack-omlx.py"))


class BridgeTest(unittest.TestCase):
    def setUp(self):
        self.model = json.loads(bridge["MODEL_FILE"].read_text())[0]["id"]

    def payload(self, field=None, **options):
        if field:
            schema = {"type": "object", "properties": {field: {"type": "array"}}}
            options["response_format"] = {"type": "json_schema", "json_schema": {"schema": schema}}
        return json.dumps({"model": self.model, **options})

    def test_forwards_worker_budgets_without_truncating(self):
        with tempfile.TemporaryDirectory() as home, patch.object(Path, "home", return_value=Path(home)), \
                patch("http.client.HTTPConnection") as connect:
            settings = Path(home) / ".omlx/settings.json"
            settings.parent.mkdir()
            settings.write_text('{"auth":{"api_key":"fixture"}}')
            response = connect.return_value.getresponse.return_value
            response.status = 200
            response.read.return_value = b'{}'
            for field, tokens in [(None, 256), (None, 384), (None, 512), ("observations", 320),
                                  ("observations", 512), ("observations", 704),
                                  ("observations", 2432), ("rules", 3072), ("colors", 768)]:
                for param in ("max_tokens", "max_completion_tokens"):
                    with self.subTest(field=field, tokens=tokens, param=param):
                        data = self.payload(field, **{param: tokens})
                        self.assertEqual(bridge["infer"](data), b'{}')
                        sent = connect.return_value.request.call_args.args[2]
                        self.assertEqual(json.loads(sent), json.loads(data))

    def test_rejects_excessive_or_ambiguous_limits_before_credentials(self):
        invalid = [self.payload(max_tokens=value) for value in (0, -1, 513, True, 1.5, "512", None)]
        invalid += [self.payload(), self.payload("rules", max_tokens=3073),
                    self.payload("colors", max_tokens=769),
                    self.payload("colors", max_completion_tokens=769),
                    self.payload("observations", max_completion_tokens=2433),
                    self.payload("other", max_tokens=704),
                    self.payload(max_tokens=384, max_completion_tokens=4000),
                    self.payload("rules", max_tokens=3072, stream=True)]
        for fields in ({"rules": {"type": "string"}}, {"observations": None},
                       {"rules": {"type": "array"}, "other": {"type": "array"}}):
            data = json.loads(self.payload("rules", max_tokens=3072))
            data["response_format"]["json_schema"]["schema"]["properties"] = fields
            invalid.append(json.dumps(data))
        with patch.object(Path, "home", side_effect=AssertionError("unexpected credential read")):
            for data in invalid:
                with self.subTest(data=data), self.assertRaises(ValueError):
                    bridge["infer"](data)

    def test_isolation_deadline_and_cancel(self):
        incoming, outgoing = os.pipe()
        replies, writer = os.pipe()
        with os.fdopen(incoming, 'rb') as source, os.fdopen(outgoing, 'wb', 0) as client, \
                os.fdopen(replies, 'rb', 0) as result, os.fdopen(writer, 'wb', 0) as target:
            command = [sys.executable, "-I", "-c",
                       "import sys,time; s=sys.stdin.read(); time.sleep(20 if s=='slow' else 0); print(s,end='')"]
            worker = threading.Thread(target=bridge['relay'], args=(source, target, command))
            worker.start()
            a, b, c = b'a'*32, b'b'*32, b'c'*32
            try:
                client.write(a+b' 46 slow\n'+b+b' 10 fast\n')
                self.assertTrue(select.select([result], [], [], 3)[0])
                self.assertEqual(result.readline(), b+b' fast\n')
                client.write(a+b' cancel\n')
                self.assertTrue(select.select([result], [], [], 2)[0])
                self.assertEqual(result.readline(), a+b' \n')
                client.write(c+b' 1 slow\n')
                self.assertTrue(select.select([result], [], [], 3)[0])
                self.assertEqual(result.readline(), c+b' \n')
                payload = b"x" * 131072
                client.write(a+b' 10 '+payload+b'\n')
                self.assertTrue(select.select([result], [], [], 5)[0])
                self.assertEqual(result.readline(), a+b' '+payload+b'\n')
                client.write(b+b' 10 '+b"x" * (bridge['LIMIT']+1)+b'\n')
                self.assertTrue(select.select([result], [], [], 3)[0])
                self.assertEqual(result.readline(), b+b' \n')
            finally:
                client.close()
                worker.join(3)

    def test_rejects_unapproved_model_before_reading_credentials(self):
        with self.assertRaises(ValueError):
            bridge['infer']('{"model":"unknown","max_tokens":12}')


if __name__ == "__main__":
    unittest.main()

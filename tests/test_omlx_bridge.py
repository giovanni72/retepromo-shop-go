"""No oMLX, credentials or OrbStack required."""
import os
from pathlib import Path
import runpy
import select
import sys
import threading
import unittest

bridge = runpy.run_path(str(Path(__file__).parents[1] / "scripts/orbstack-omlx.py"))


class BridgeTest(unittest.TestCase):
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

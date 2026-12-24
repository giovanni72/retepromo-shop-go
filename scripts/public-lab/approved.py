from pathlib import Path
import hashlib,json,sys
pin,endpoint,key,directory,channel,seq,digest=sys.argv[1:]
d=Path('cmd/vps-installer')
def sh(name):return (d/(name+'.sh')).read_text()
def literal(name,start):return (d/(name+'.go')).read_text().split(start+chr(96))[1].split(chr(96))[0]
def quote(s):return "'"+s.replace("'","'\\''")+"'"
def svc(script):return "runuser -u retepromo -- env HOME=/home/retepromo XDG_RUNTIME_DIR=/run/user/$(id -u retepromo) bash -euo pipefail -c "+quote("umask 077; cd /home/retepromo/.local/share/rp-shop\n"+script)
id='vps-'+hashlib.sha256(pin.encode()).hexdigest()[:12]
node='node='+id+'\n'
m=dict(inspect=literal('main','const inspect = '),system=node+sh('system'),db=node+"origin='http://localhost:8000'\nenvironment=local\n"+sh('database'),arch='dpkg --print-architecture',release=svc(f'candidate=$PWD/control/releases/{directory}\nfeed=$PWD/distribution-{seq}.json\nchannel={channel}\nexpected={digest}\n'+sh('release')),services=node+svc(sh('services')),csr=svc(literal('network','asService(')),edge=svc('hub=10.50.0.1\naddress=10.50.0.2\n'+node+sh('edge')),host='cat /etc/ssh/ssh_host_ed25519_key.pub',access=svc(literal('register','asService(')),retire=node+sh('retire'))

m['tunnel']=f'endpoint={endpoint}\npublic={key}\naddress=10.50.0.2\n'+sh('tunnel')
m['renew']=svc('cat >bin/renew;chmod 700 bin/renew')
m['peer']='wg pubkey </opt/retepromo/wg.key'
m['stop']='systemctl disable --now wg-quick@rp-node'
print(json.dumps(m))

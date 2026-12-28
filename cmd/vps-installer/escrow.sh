tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
tar -cf - store.env shops.env vault/password | age -a -r "$recipient" >"$tmp/keys.age"
digest=$(sha256sum "$tmp/keys.age" |cut -d' ' -f1)
sftp -b - rp-vault >&2 <<SFTP
put $tmp/keys.age ${vault_base}recovery-$digest.age
get ${vault_base}recovery-$digest.age $tmp/check.age
SFTP
cmp "$tmp/keys.age" "$tmp/check.age"
cat "$tmp/keys.age"

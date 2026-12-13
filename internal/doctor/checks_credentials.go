package doctor

// S3: the global credentials store (`ai-specs credentials`) status. It reads the
// store's metadata and decrypts only to count, so no value ever reaches a row.

import (
	"strconv"
	"strings"

	"ai-specs.dev/ai-specs/internal/credentials"
	"ai-specs.dev/ai-specs/internal/sync"
)

// checkCredentials speaks only when the store exists, or when managed mcp-gateway
// needs admin secrets and the store is absent. A broken store is an ERROR: every
// credentials lookup then reads as empty, so the gateway would fail with a
// misleading "missing credentials" instead of naming the real damage.
func (d *Doctor) checkCredentials() {
	dir := credentials.DefaultDir()
	if dir == "" {
		return
	}
	st := credentials.Store{Dir: dir}.Status()
	if !st.Exists {
		cfg := sync.GatewayManagedConfigFor(d.Root)
		if !cfg.Active {
			return
		}
		d.add(INFO, "credentials", "no global store at "+dir+" yet",
			"add the managed mcp-gateway admin secrets with ai-specs credentials set "+cfg.EmailEnv+
				" and ai-specs credentials set "+cfg.PasswordEnv)
		return
	}
	switch {
	case st.Err != nil:
		d.add(ERROR, "credentials", "global store at "+dir+" cannot be read: "+st.Err.Error(),
			"restore "+dir+"/key and "+dir+"/store.enc from a backup, or move "+dir+
				" aside and add the secrets again with ai-specs credentials set")
	case len(st.LoosePerms) > 0:
		d.add(WARN, "credentials", "global store at "+dir+" has loose permissions: "+strings.Join(st.LoosePerms, ", "),
			"chmod 700 "+dir+"; chmod 600 "+dir+"/key "+dir+"/store.enc")
	default:
		d.add(OK, "credentials", "global store at "+dir+": "+strconv.Itoa(st.Count)+
			" secret(s), encrypted (values never shown)")
	}
}

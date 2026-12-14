// Package deliveryledger holds the root module's delivery vocabulary (ROB-6 S2, C3): the
// closed provider set the `ai-specs delivery` verbs accept. It never reaches the ledger
// store: the store is reached only from internal/cli, the entrypoint that the S14 guard
// (TestOnlyTheEntrypointReachesTheLedgerStore) allows. The ledger itself stores the
// provider name opaque; only this list knows which hosts exist.
package deliveryledger

// Providers is the closed host vocabulary the delivery verbs accept.
var Providers = []string{"github", "gitlab", "bitbucket"}

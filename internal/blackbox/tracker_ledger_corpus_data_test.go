package blackbox

// trackerLedgerCorpusDocs holds the pinned tracker corpus documents by file name.
// They live in Go so no fixture file enters the embedded catalog.
var trackerLedgerCorpusDocs = map[string]string{
	"01-dormant-no-witness.json": `{
  "label": "no witness is dormant, never bound",
  "witness": null,
  "checkpoint": "work-start",
  "mode": "warn",
  "expected": {
    "decision": "dormant",
    "reason": "witness-missing",
    "active": false,
    "conflict": false,
    "exit": 0,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"02-empty-store-warn-work-start.json": `{
  "label": "bound + empty store + warn + work-start allows",
  "witness": {
    "state": "bound"
  },
  "checkpoint": "work-start",
  "mode": "warn",
  "expected": {
    "decision": "allow",
    "reason": "needs-item",
    "active": true,
    "conflict": false,
    "exit": 0,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"03-empty-store-ask-apply-start.json": `{
  "label": "bound + empty store + ask + apply-start asks",
  "witness": {
    "state": "bound"
  },
  "checkpoint": "apply-start",
  "mode": "ask",
  "expected": {
    "decision": "ask",
    "reason": "needs-item",
    "active": true,
    "conflict": false,
    "exit": 0,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"04-empty-store-always-apply-start.json": `{
  "label": "bound + empty store + always + apply-start blocks",
  "witness": {
    "state": "bound"
  },
  "checkpoint": "apply-start",
  "mode": "always",
  "expected": {
    "decision": "block",
    "reason": "needs-item",
    "active": true,
    "conflict": false,
    "exit": 2,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"05-consistent-evidence-allow.json": `{
  "label": "bound + open item + consistent evidence allows",
  "witness": {
    "state": "bound"
  },
  "store": {
    "items": [
      {
        "status": "open",
        "item_id": "T-1"
      }
    ]
  },
  "evidence": {
    "local": "T-1",
    "remote": "T-1",
    "code": "T-1",
    "git": "T-1"
  },
  "checkpoint": "apply-start",
  "mode": "warn",
  "expected": {
    "decision": "allow",
    "reason": "",
    "active": true,
    "conflict": false,
    "exit": 0,
    "doctor": "OK"
  },
  "kind": "verdict"
}
`,
	"06-four-side-conflict-ask.json": `{
  "label": "four-side disagreement asks in ask mode",
  "witness": {
    "state": "bound"
  },
  "store": {
    "items": [
      {
        "status": "open",
        "item_id": "T-1"
      }
    ]
  },
  "evidence": {
    "local": "T-1",
    "remote": "T-2",
    "code": "",
    "git": "T-1"
  },
  "checkpoint": "apply-start",
  "mode": "ask",
  "expected": {
    "decision": "ask",
    "reason": "conflict",
    "active": true,
    "conflict": true,
    "exit": 0,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"07-four-side-conflict-always-block.json": `{
  "label": "four-side disagreement blocks in always mode",
  "witness": {
    "state": "bound"
  },
  "store": {
    "items": [
      {
        "status": "open",
        "item_id": "T-1"
      }
    ]
  },
  "evidence": {
    "local": "T-1",
    "remote": "T-2",
    "code": "",
    "git": "T-1"
  },
  "checkpoint": "apply-start",
  "mode": "always",
  "expected": {
    "decision": "block",
    "reason": "conflict",
    "active": true,
    "conflict": true,
    "exit": 2,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"08-persisted-decide-then-regrade.json": `{
  "label": "a persisted adjudication allows the same checkpoint",
  "witness": {
    "state": "bound"
  },
  "store": {
    "items": [
      {
        "status": "open",
        "item_id": "T-1"
      }
    ]
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "ask",
      "evidence": {
        "local": "T-1",
        "remote": "T-2",
        "code": "",
        "git": "T-1"
      },
      "decide": {
        "kind": "adjudicate",
        "choice": "local"
      },
      "expected": {
        "decision": "allow",
        "reason": "adjudicated",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    },
    {
      "checkpoint": "apply-start",
      "mode": "ask",
      "evidence": {
        "local": "T-1",
        "remote": "T-2",
        "code": "",
        "git": "T-1"
      },
      "expected": {
        "decision": "allow",
        "reason": "adjudicated",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    }
  ],
  "kind": "verdict"
}
`,
	"09-opt-out-checkpoint-scoped.json": `{
  "label": "an ask opt-out covers the lifecycle",
  "witness": {
    "state": "bound"
  },
  "store": {
    "items": [
      {
        "status": "open",
        "item_id": "T-1"
      }
    ]
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "ask",
      "evidence": {
        "local": "T-1",
        "remote": "T-2",
        "code": "",
        "git": "T-1"
      },
      "decide": {
        "kind": "opt-out",
        "choice": "continue"
      },
      "expected": {
        "decision": "allow",
        "reason": "opt-out",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    },
    {
      "checkpoint": "pre-merge",
      "mode": "ask",
      "evidence": {
        "local": "T-1",
        "remote": "T-2",
        "code": "",
        "git": "T-1"
      },
      "expected": {
        "decision": "allow",
        "reason": "opt-out",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    }
  ],
  "kind": "verdict"
}
`,
	"10-closed-item-not-reopened.json": `{
  "label": "a closed item is never reopened as primary",
  "witness": {
    "state": "bound"
  },
  "change": "fixture-change",
  "store": {
    "items": [
      {
        "status": "closed",
        "slug": "fixture-change",
        "item_id": "T-old"
      }
    ]
  },
  "checkpoint": "apply-start",
  "mode": "always",
  "expected": {
    "decision": "block",
    "reason": "needs-item",
    "active": true,
    "conflict": false,
    "exit": 2,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"11-closed-plus-new-open-allows.json": `{
  "label": "new work on a reused branch opens a new item",
  "witness": {
    "state": "bound"
  },
  "change": "fixture-change",
  "store": {
    "items": [
      {
        "status": "closed",
        "slug": "fixture-change",
        "item_id": "T-old"
      },
      {
        "status": "open",
        "slug": "fixture-change",
        "item_id": "T-new"
      }
    ]
  },
  "evidence": {
    "local": "T-new",
    "remote": "T-new",
    "code": "",
    "git": ""
  },
  "checkpoint": "apply-start",
  "mode": "warn",
  "expected": {
    "decision": "allow",
    "reason": "",
    "active": true,
    "conflict": false,
    "exit": 0,
    "doctor": "OK"
  },
  "kind": "verdict"
}
`,
	"12-two-open-items-conflict-warn.json": `{
  "label": "two open items are a conflict, not a pick (warn)",
  "witness": {
    "state": "bound"
  },
  "store": {
    "items": [
      {
        "status": "open",
        "item_id": "T-1"
      },
      {
        "status": "open",
        "item_id": "T-2"
      }
    ]
  },
  "checkpoint": "apply-start",
  "mode": "warn",
  "expected": {
    "decision": "allow",
    "reason": "conflict",
    "active": true,
    "conflict": true,
    "exit": 0,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"13-two-open-items-conflict-always.json": `{
  "label": "two open items block in always",
  "witness": {
    "state": "bound"
  },
  "store": {
    "items": [
      {
        "status": "open",
        "item_id": "T-1"
      },
      {
        "status": "open",
        "item_id": "T-2"
      }
    ]
  },
  "checkpoint": "apply-start",
  "mode": "always",
  "expected": {
    "decision": "block",
    "reason": "conflict",
    "active": true,
    "conflict": true,
    "exit": 2,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"14-detached-head-always-pre-merge.json": `{
  "label": "detached HEAD blocks pre-merge in always",
  "witness": {
    "state": "bound"
  },
  "detached": true,
  "checkpoint": "pre-merge",
  "mode": "always",
  "expected": {
    "decision": "block",
    "reason": "identity_unavailable",
    "active": true,
    "conflict": false,
    "exit": 2,
    "doctor": "OK"
  },
  "kind": "verdict"
}
`,
	"15-detached-head-warn.json": `{
  "label": "detached HEAD reports without blocking in warn",
  "witness": {
    "state": "bound"
  },
  "detached": true,
  "checkpoint": "apply-start",
  "mode": "warn",
  "expected": {
    "decision": "allow",
    "reason": "identity_unavailable",
    "active": true,
    "conflict": false,
    "exit": 0,
    "doctor": "OK"
  },
  "kind": "verdict"
}
`,
	"16-store-corrupt-warn.json": `{
  "label": "corrupt store is unevaluable, never synthesized (warn)",
  "witness": {
    "state": "bound"
  },
  "store": "corrupt",
  "checkpoint": "apply-start",
  "mode": "warn",
  "expected": {
    "decision": "unevaluable",
    "reason": "store-corrupt",
    "active": true,
    "conflict": false,
    "exit": 0,
    "doctor": "ERROR"
  },
  "kind": "verdict"
}
`,
	"17-store-corrupt-always.json": `{
  "label": "corrupt store fails open even in always",
  "witness": {
    "state": "bound"
  },
  "store": "corrupt",
  "checkpoint": "apply-start",
  "mode": "always",
  "expected": {
    "decision": "unevaluable",
    "reason": "store-corrupt",
    "active": true,
    "conflict": false,
    "exit": 0,
    "doctor": "ERROR"
  },
  "kind": "verdict"
}
`,
	"18-ambiguous-witness-warn.json": `{
  "label": "ambiguous witness is dormant with a WARN",
  "witness": {
    "state": "ambiguous",
    "recipe_id": "",
    "candidates": [
      "test-tracker-ledger",
      "test-tracker-ledger-conflict"
    ]
  },
  "checkpoint": "work-start",
  "mode": "warn",
  "expected": {
    "decision": "dormant",
    "reason": "ambiguous",
    "active": false,
    "conflict": false,
    "exit": 0,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"19-declared-not-bound-warn.json": `{
  "label": "declared-not-bound witness is dormant with a WARN",
  "witness": {
    "state": "declared-not-bound",
    "recipe_id": ""
  },
  "checkpoint": "apply-start",
  "mode": "warn",
  "expected": {
    "decision": "dormant",
    "reason": "declared-not-bound",
    "active": false,
    "conflict": false,
    "exit": 0,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"20-unbound-witness-info.json": `{
  "label": "unbound witness is dormant with an INFO",
  "witness": {
    "state": "unbound",
    "recipe_id": ""
  },
  "checkpoint": "work-start",
  "mode": "warn",
  "expected": {
    "decision": "dormant",
    "reason": "unbound",
    "active": false,
    "conflict": false,
    "exit": 0,
    "doctor": "INFO"
  },
  "kind": "verdict"
}
`,
	"21-pr-review-always-block.json": `{
  "label": "pr-review blocks a missing item in always",
  "witness": {
    "state": "bound"
  },
  "checkpoint": "pr-review",
  "mode": "always",
  "expected": {
    "decision": "block",
    "reason": "needs-item",
    "active": true,
    "conflict": false,
    "exit": 2,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"22-archive-close-warn-missing-item.json": `{
  "label": "archive-close reports a missing close decision in warn",
  "witness": {
    "state": "bound"
  },
  "checkpoint": "archive-close",
  "mode": "warn",
  "expected": {
    "decision": "allow",
    "reason": "needs-item",
    "active": true,
    "conflict": false,
    "exit": 0,
    "doctor": "WARN"
  },
  "kind": "verdict"
}
`,
	"23-missing-binary-fails-open.json": `{
  "label": "a missing binary fails open at the work-start host",
  "kind": "bridge",
  "host": "plan-build-gate",
  "scenario": "missing-binary",
  "ledger_mode": "always",
  "expected_exit": 0
}
`,
	"24-openspec-path-never-blocked.json": `{
  "label": "openspec/** is never blocked by the path host",
  "kind": "bridge",
  "host": "plan-build-gate",
  "scenario": "openspec-path",
  "ledger_mode": "always",
  "expected_exit": 0
}
`,
	"25-empty-store-ask-opt-out.json": `{
  "label": "a fresh binding answers the ask prompt with a lifecycle-scoped opt-out",
  "witness": {
    "state": "bound"
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "ask",
      "decide": {
        "checkpoint": "apply-start",
        "kind": "opt-out",
        "choice": "continue"
      },
      "expected": {
        "decision": "allow",
        "reason": "opt-out",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    },
    {
      "checkpoint": "pre-merge",
      "mode": "ask",
      "expected": {
        "decision": "allow",
        "reason": "opt-out",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    }
  ],
  "kind": "verdict"
}
`,
	"26-open-then-allow.json": `{
  "label": "an explicit local-only open remains non-compliant (open-then-report)",
  "witness": {
    "state": "bound"
  },
  "change": "write-change",
  "store": {
    "items": []
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "warn",
      "write": {
        "kind": "open"
      },
      "expected": {
        "decision": "allow",
        "reason": "needs-item",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "WARN",
        "write": {
          "kind": "open",
          "applied": true,
          "reason": ""
        }
      }
    },
    {
      "checkpoint": "apply-start",
      "mode": "warn",
      "expected": {
        "decision": "allow",
        "reason": "needs-item",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "WARN"
      }
    }
  ],
  "kind": "verdict"
}
`,
	"27-code-vs-ledger-conflict.json": `{
  "label": "a code-vs-ledger mismatch conflicts at apply-start and pre-merge with remote absent",
  "witness": {
    "state": "bound"
  },
  "change": "conflict-change",
  "store": {
    "items": [
      {
        "slug": "conflict-change",
        "item_id": "card-local"
      }
    ]
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "always",
      "evidence": {
        "local": "",
        "remote": "",
        "code": "card-other",
        "git": ""
      },
      "expected": {
        "decision": "block",
        "reason": "conflict",
        "active": true,
        "conflict": true,
        "exit": 2,
        "doctor": "WARN"
      }
    },
    {
      "checkpoint": "pre-merge",
      "mode": "always",
      "evidence": {
        "local": "",
        "remote": "",
        "code": "card-other",
        "git": ""
      },
      "expected": {
        "decision": "block",
        "reason": "conflict",
        "active": true,
        "conflict": true,
        "exit": 2,
        "doctor": "WARN"
      }
    }
  ],
  "kind": "verdict"
}
`,
	"28-tracker-none-exemption.json": `{
  "label": "a tracker.none exemption is recorded and honored at every checkpoint (tracker.none)",
  "witness": {
    "state": "bound"
  },
  "change": "exempt-change",
  "tracker_none": "\nno tracker card for this spike\n",
  "store": {
    "items": []
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "always",
      "write": {
        "kind": "exempt",
        "reason": "no tracker card for this spike"
      },
      "expected": {
        "decision": "allow",
        "reason": "exempt",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK",
        "write": {
          "kind": "exempt",
          "applied": true,
          "reason": ""
        }
      }
    },
    {
      "checkpoint": "work-start",
      "mode": "always",
      "expected": {
        "decision": "allow",
        "reason": "exempt",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    },
    {
      "checkpoint": "pr-review",
      "mode": "always",
      "expected": {
        "decision": "allow",
        "reason": "exempt",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    },
    {
      "checkpoint": "pre-merge",
      "mode": "always",
      "expected": {
        "decision": "allow",
        "reason": "exempt",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    },
    {
      "checkpoint": "archive-close",
      "mode": "always",
      "expected": {
        "decision": "allow",
        "reason": "exempt",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    }
  ],
  "store_pin": {
    "items": 1,
    "unique_ids": 1,
    "open_items": 1,
    "exemption": "no tracker card for this spike"
  },
  "kind": "verdict"
}
`,
	"29-idempotent-reopen.json": `{
  "label": "a retried local-only open remains non-compliant and does not add a second item",
  "witness": {
    "state": "bound"
  },
  "change": "reopen-change",
  "store": {
    "items": []
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "always",
      "write": {
        "kind": "open"
      },
      "expected": {
        "decision": "block",
        "reason": "needs-item",
        "active": true,
        "conflict": false,
        "exit": 2,
        "doctor": "WARN",
        "write": {
          "kind": "open",
          "applied": true,
          "reason": ""
        }
      }
    },
    {
      "checkpoint": "apply-start",
      "mode": "always",
      "write": {
        "kind": "open"
      },
      "expected": {
        "decision": "block",
        "reason": "needs-item",
        "active": true,
        "conflict": false,
        "exit": 2,
        "doctor": "WARN",
        "write": {
          "kind": "open",
          "applied": false,
          "reason": "already-open"
        }
      }
    }
  ],
  "store_pin": {
    "items": 1,
    "unique_ids": 1,
    "open_items": 1
  },
  "kind": "verdict"
}
`,
	"30-link-mismatch.json": `{
  "label": "a link write moves the local side, so a code link mismatch conflicts (link mismatch)",
  "witness": {
    "state": "bound"
  },
  "change": "link-change",
  "store": {
    "items": [
      {
        "slug": "link-change",
        "item_id": "card-local",
        "decisions": [
          {
            "kind": "open"
          }
        ]
      }
    ]
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "always",
      "write": {
        "kind": "link",
        "item_id": "card-linked",
        "url": "https://trello.com/c/linked",
        "native_type": "card",
        "state": "in-progress",
        "provider": {
          "list": "In Progress"
        }
      },
      "expected": {
        "decision": "allow",
        "reason": "",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK",
        "write": {
          "kind": "link",
          "applied": true,
          "reason": ""
        }
      }
    },
    {
      "checkpoint": "apply-start",
      "mode": "always",
      "evidence": {
        "local": "",
        "remote": "",
        "code": "card-local",
        "git": ""
      },
      "expected": {
        "decision": "block",
        "reason": "conflict",
        "active": true,
        "conflict": true,
        "exit": 2,
        "doctor": "WARN"
      }
    }
  ],
  "kind": "verdict"
}
`,
	"31-same-second-item-id-collision.json": `{
  "label": "local-only close then re-open inside one second keeps ids unique (same-second)",
  "witness": {
    "state": "bound"
  },
  "change": "collision-change",
  "store": {
    "items": []
  },
  "steps": [
    {
      "checkpoint": "archive-close",
      "mode": "always",
      "write": {
        "kind": "open"
      },
      "expected": {
        "decision": "block",
        "reason": "needs-item",
        "active": true,
        "conflict": false,
        "exit": 2,
        "doctor": "WARN",
        "write": {
          "kind": "open",
          "applied": true,
          "reason": ""
        }
      }
    },
    {
      "checkpoint": "archive-close",
      "mode": "always",
      "write": {
        "kind": "close"
      },
      "expected": {
        "decision": "block",
        "reason": "needs-item",
        "active": true,
        "conflict": false,
        "exit": 2,
        "doctor": "WARN",
        "write": {
          "kind": "close",
          "applied": true,
          "reason": ""
        }
      }
    },
    {
      "checkpoint": "apply-start",
      "mode": "always",
      "write": {
        "kind": "open"
      },
      "expected": {
        "decision": "block",
        "reason": "needs-item",
        "active": true,
        "conflict": false,
        "exit": 2,
        "doctor": "WARN",
        "write": {
          "kind": "open",
          "applied": true,
          "reason": ""
        }
      }
    }
  ],
  "store_pin": {
    "items": 2,
    "unique_ids": 2,
    "open_items": 1
  },
  "kind": "verdict"
}
`,
	"32-change-ambiguous-refuse.json": `{
  "label": "a change-ambiguous write is refused without an explicit slug, while explicit bind works (change-ambiguous)",
  "witness": {
    "state": "bound"
  },
  "change": [
    "alpha-change",
    "beta-change"
  ],
  "store": {
    "items": []
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "always",
      "write": {
        "kind": "open"
      },
      "expected": {
        "exit": 2,
        "stdout_json": false
      }
    },
    {
      "checkpoint": "apply-start",
      "mode": "always",
      "write": {
        "kind": "bind",
        "item_id": "alpha-card",
        "change": "alpha-change"
      },
      "expected": {
        "decision": "allow",
        "reason": "",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK",
        "write": {
          "kind": "bind",
          "applied": true,
          "reason": ""
        }
      }
    }
  ],
  "store_pin": {
    "items": 1,
    "unique_ids": 1,
    "open_items": 1,
    "change": "alpha-change"
  },
  "kind": "verdict"
}
`,
	"33-write-failure-exit-2.json": `{
  "label": "a failed write persists nothing and exits 2 with no stdout JSON (write-failure)",
  "witness": {
    "state": "bound"
  },
  "change": "failure-change",
  "store": {
    "items": [
      {
        "slug": "failure-change",
        "item_id": "card-local"
      }
    ]
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "warn",
      "write": {
        "kind": "link"
      },
      "expected": {
        "exit": 2,
        "stdout_json": false
      }
    },
    {
      "checkpoint": "apply-start",
      "mode": "warn",
      "evidence": {
        "local": "",
        "remote": "",
        "code": "card-local",
        "git": ""
      },
      "expected": {
        "decision": "allow",
        "reason": "",
        "active": true,
        "conflict": false,
        "exit": 0,
        "doctor": "OK"
      }
    }
  ],
  "store_pin": {
    "items": 1,
    "unique_ids": 1,
    "open_items": 1
  },
  "kind": "verdict"
}
`,
	"34-byte-stable-regrade.json": `{
  "label": "the same conflict grade twice is byte-stable after recorded_at normalization (byte-stable)",
  "witness": {
    "state": "bound"
  },
  "change": "stable-change",
  "store": {
    "items": [
      {
        "slug": "stable-change",
        "item_id": "card-local"
      }
    ]
  },
  "steps": [
    {
      "checkpoint": "apply-start",
      "mode": "ask",
      "evidence": {
        "local": "",
        "remote": "",
        "code": "card-other",
        "git": ""
      },
      "expected": {
        "decision": "ask",
        "reason": "conflict",
        "active": true,
        "conflict": true,
        "exit": 0,
        "doctor": "WARN"
      }
    },
    {
      "checkpoint": "apply-start",
      "mode": "ask",
      "evidence": {
        "local": "",
        "remote": "",
        "code": "card-other",
        "git": ""
      },
      "expected": {
        "decision": "ask",
        "reason": "conflict",
        "active": true,
        "conflict": true,
        "exit": 0,
        "doctor": "WARN"
      }
    }
  ],
  "kind": "verdict"
}
`,
}

package gateway

// ROB-3 R2 item 2: two first boots that run at the same time converge on one
// administrator. Each boot finds no stored administrator and generates its own
// password; the store keeps exactly one winner and both boots sign in with it.

import (
	"context"
	"sync"
	"testing"
)

func TestGatewayUpConcurrentFirstBootsConverge(t *testing.T) {
	fake := newFakeGateway(t)
	store := isolatedCredentials(t)
	const boots = 2
	roots := make([]string, boots)
	homes := make([]string, boots)
	for i := range roots {
		roots[i] = managedProject(t, fake.srv.URL)
		homes[i] = t.TempDir()
	}
	results := make([]Result, boots)
	errs := make([]error, boots)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < boots; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = Up(context.Background(), roots[i], adminInfo(fake.srv.URL), Options{
				Home: homes[i], Runner: noopRunner,
			})
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("boot %d: %v", i, err)
		}
	}

	values := storedValues(t, store)
	email, password := values["METAMCP_ADMIN_EMAIL"], values["METAMCP_ADMIN_PASSWORD"]
	if email == "" || password == "" {
		t.Fatal("the store lacks an administrator value after two first boots")
	}
	stored := map[string]int{}
	for _, result := range results {
		for _, name := range result.StoredCredentials {
			stored[name]++
		}
	}
	for _, name := range []string{"METAMCP_ADMIN_EMAIL", "METAMCP_ADMIN_PASSWORD"} {
		if stored[name] != 1 {
			t.Fatalf("%s was stored by %d boots, want exactly one winner", name, stored[name])
		}
	}
	logins := fake.loginsSeen()
	if len(logins) != boots {
		t.Fatalf("administrator sign-ins = %d, want %d", len(logins), boots)
	}
	for _, login := range logins {
		if login.email != email || login.password != password {
			t.Fatal("a boot signed in with values that differ from the stored winner")
		}
	}
}

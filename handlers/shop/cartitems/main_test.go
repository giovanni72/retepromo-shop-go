package cartitems_test

import (
	"os"
	"testing"

	"app/tests"
)

func TestMain(m *testing.M) { os.Exit(tests.RunPostgres(m)) }

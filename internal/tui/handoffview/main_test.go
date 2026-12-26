package handoffview

import (
	"os"
	"testing"

	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

func TestMain(m *testing.M) { os.Exit(fixturedb.DemoMain(m)) }

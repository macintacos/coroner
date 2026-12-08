package viewer_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/viewer"
)

var _ = DescribeTable("short names",
	func(names, want []string) {
		Expect(viewer.ShortNames(names)).To(Equal(want))
	},
	Entry("the INC-7314 overlay",
		[]string{"inc-7314-checkout", "inc-7314-ledger-db", "ledger-v4.12-rollout", "inc-7314-edge-tls", "inc-7314-customer-impact"},
		[]string{"checkout", "ledger-db", "ledger-v4.12-rollout", "edge-tls", "customer-impact"}),
	Entry("one timeline", []string{"inc-7314-checkout"}, []string{"inc-7314-checkout"}),
	Entry("no shared prefix",
		[]string{"mongo-failover", "checkout-latency-regression"},
		[]string{"mongo-failover", "checkout-latency-regression"}),
	Entry("the longest shared prefix",
		[]string{"inc-7314-ledger-db", "inc-7314-ledger-api", "inc-7314-checkout"},
		[]string{"db", "api", "checkout"}),
	Entry("a name that starts another", []string{"a-b", "a-b-c"}, []string{"b", "b-c"}),
	Entry("a name ending in -", []string{"x-", "x-y"}, []string{"x-", "y"}),
	Entry("short forms that would match stay whole",
		[]string{"a-b-c", "a-b-e", "d-c", "d-f"},
		[]string{"a-b-c", "e", "d-c", "f"}),
	Entry("a short form matching another's whole name",
		[]string{"c", "a-c", "a-d"},
		[]string{"c", "a-c", "d"}),
	Entry("a whole name a revert makes match another's short form",
		[]string{"b-c", "x-b-c", "x-d", "y-x-b-c", "y-z"},
		[]string{"b-c", "x-b-c", "d", "y-x-b-c", "z"}),
)

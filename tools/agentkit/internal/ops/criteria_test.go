// SPDX-License-Identifier: AGPL-3.0-only

package ops

import (
	"reflect"
	"testing"
)

func TestAcceptanceCriteriaKeepsCheckedState(t *testing.T) {
	want := []criterion{{"open item", false}, {"done item", true}, {"done upper", true}}
	for _, heading := range []string{"### Done when", "## Acceptance criteria", "### 受け入れ基準"} {
		t.Run(heading, func(t *testing.T) {
			body := "## Summary\n\n- [x] not a criterion\n\n" + heading + "\n\n- [ ] open item\n- [x] done item\n- [X] done upper\n\n## Notes\n\n- [ ] not a criterion either\n"
			if got := acceptanceCriteria(body); !reflect.DeepEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

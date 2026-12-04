package migrations

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// With the owner's database live, a released migration never changes and a
// new one never takes a number at or below the last released (slice 2a
// plan, section 3). goose refuses to migrate a database that has not
// applied a number below the highest it has applied, naming the missing
// numbers, since the store's provider allows no out-of-order migration; so
// baton migrate and baton serve would refuse such a build on an upgraded
// database. An edited file would leave upgraded databases unlike new ones.

// released are the released migrations, and those pinned for their release
// above lastReleased, by file, with each file's SHA-256: the SQL files and
// the Go migrations.
var released = map[string]string{
	"00001_instance.sql":                  "d4ee97ddc46b727cc2847194aef9b534a8756e0ce51793614ec4a1ac684dee21",
	"00002_workspace.sql":                 "f42e20ecaf7707da64adb92e8026a27144a37536c164b6ec76fb4dfa23ddf89a",
	"00003_events.sql":                    "03edd4c5f786ae1ee9f7057d73e8bdad017f4869502779442d1be74084300538",
	"00004_event_append_only.go":          "ab58ec6e7756ef55e9aef7c148788b029468b79263e067e6157b2c9274bc1c6e",
	"01000_connection_install_live.sql":   "7001625b0246f79ccb98a0d10b4cf03b676cc74405befe9053e342dafde4499c",
	"01001_credential_parent.sql":         "8c579f215875fef6b9a06c5fdba17451a25bbd6d4ff2918e90346e3cbf153427",
	"05000_summary_entry.sql":             "5b3c6e5635bd8999fdf641cb742197f6a3fa3eaaf785d33d3aacae01bece530d",
	"05001_ticket_2a.sql":                 "3fd071e036dab6ccd0f590831cae52f0044767cd0ba302c04edf49b3104ba69f",
	"05002_summary_backfill.sql":          "d765a1ab0605e893fd8fe0c73459bc1b210b1e3f4707f76c02d06f0590775955",
	"05003_summary_seq.sql":               "dc68474447c0ba839de97bdbdbeae2ff628501deede6de7cb81f12920bba95a0",
	"06000_decision.sql":                  "f98722f7dda51a740dcb074dd49a47ba876dbf6b36414822fd5f02b0c28ce7f7",
	"06001_wait.sql":                      "4e6b6978cdd8549db48ca8986c6f99f53a18e8b5116ae8e7f703607e08074c04",
	"06002_entry_decision.sql":            "7533fdcb03afdb9bf219688b3bf5a24ae168994ce983fde588183cfd01654b63",
	"06003_answer_insert_only.go":         "36ee9b07efcd54a934a96b418906e086c567522381efeae94ebe17eeb50e143a",
	"07000_enrolment_request.sql":         "20274f79e7f00c5d791057f4acad445c42cfa9a099d4a6af290d5c68707c3f39",
	"07001_proposal.sql":                  "f9e81e431a2afcf34751367e8890ec75b1969f3d5ab52c95fd057ec2bce7510a",
	"07002_grant.sql":                     "479bd5fe11f3762eaf84a3f22e8e631c6fdff9d55bac963132293338c18fb25c",
	"07003_made_by.sql":                   "b7e787958065109f8e80eeaf0ea6ff3291bc816ea9d72ff2fbf952ee6f2e03e0",
	"07500_actor_settings.sql":            "25b2d74ce406b6cf69925b8a3de684bdea01e8a28fa76494d18f40ef3da1b51b",
	"08000_item.sql":                      "9062242669920c986b4babcca2ff4144e363326296bfe718d19e06b80501cd00",
	"08001_link.sql":                      "e8df7d8c36202f9ba760ab0dfc986aade6443a638f794e5d8ae8ca91ec948013",
	"08002_ticket_parent.sql":             "ba26a05b471911039b13cbe7fb964b929d269f6e4ce501ed8c8f644583f7bbbc",
	"08003_wait_kinds.sql":                "2b35685dd545c9d0bcd1c117f24c8b281d634741ec5a4eab5eaba8e57ddfd919",
	"08004_event_audience.sql":            "49386c0f8cd0c9ad4780ac70a0a4bb687c073d848b4c18839448d6a0002e0170",
	"08005_read_marker.sql":               "68e6bbe74d86574f49df9a9120a0cf7a69dcc5723a391301603832ef0a30e303",
	"08006_approval_backfill.go":          "c82b542326b5b6c59941a1693f8c7e41d312e1de32b70cc96fedf244baf98ba2",
	"08007_decision_about_looks.sql":      "008a8cf691f255426e0b612622a4c32ca718d1edcffb977e4e3b9bd60e1ba584",
	"08100_attachment.sql":                "61a47d4c3c3a9d01880b59fe4aafe3d08f705abf9e617cf92cf78981eb2e5e30",
	"08101_lint.sql":                      "af3c2dba9341a6515b2fe7fe30ed1757d5c493198be03ca60dd33aba936cf234",
	"08102_template.sql":                  "2ad16c07f2f110e02b2b42b48f7c6e9c14583a47df4edb37866e7cabacc46129",
	"08103_decision_pictures.sql":         "5e3f742862bf7d4a1fcc6d4018f03055776b4e01344b7ddbc74f4877a3a9795e",
	"08104_redaction.go":                  "8871aced941423c2a7286f305866bf49aa8fe96fa0310fa9d1b91dfceca08ab5",
	"08105_security_event_operation.sql":  "546a024c2b987a649feab1dd8bd771db1f5125fc581984b21abc36637fce3e0e",
	"08200_session_seq.sql":               "62da9cb190dd8f8f8142aa9beff3f691188633059daa83da6ea011d701555376",
	"08201_item_source.sql":               "fa107b055fd7d0c00e0e4d6c3917a80e9278990280d9f9ff24a6b42cafc4549c",
	"08202_proposal_move_edge.sql":        "feb7f02039f8ca89e119dc3754dd1cdb41c95d12a618a105fc4311eb1f77de2d",
	"08203_entry_mention.sql":             "7601a33bde51c80e5e43da2c6c17fe542dd3c098b1068bc455557b528ef4d14c",
	"11000_claim.sql":                     "9ebc5af81d083fa761d08d532880e552d1f7f5243c4ac4abdaa36876682f0310",
	"11001_saved_view.sql":                "bda1aad84c63bf50dd2afff6195851e9b0446ebd718e201e3b27364b3a952e65",
	"11002_session_notice.sql":            "7ec6a379631cf44fb1cbd9838c49d4fc9564833e130a34dd31efa42d85217126",
	"11003_claim_one_active.go":           "b9d14a792280dff147f81761ea602dda242671f3528031040659f76482ced05e",
	"11004_claim_idle_stop.sql":           "a11ab02540f46e268131fca2c413c59fd857c88a7592fee14daa061a45245215",
	"11005_ticket_self_reviewed.sql":      "5857c21a03dfdf496f9c4710cced74094bda12106d2bef14431aa0bad2fea358",
	"11006_event_type.sql":                "bfc4953c98a8db0acdf58ba914cd9017f4d040de8730b58a1aae24176d979d44",
	"11007_security_event_actor.sql":      "ab7dd518f1df617d3089e0ee4fd12a2e166df43e2fffbc6791d3b90556848cfd",
	"11100_focus.sql":                     "0e11bc53c300d85c8841d92b737568c5f1ffa1e3e0a8aea90422b82569d6e192",
	"11101_membership_arcs.sql":           "aaa62bbd4820ac701e6950a690b078c402d14690a7ec84d71bd673807a148b55",
	"11102_arc_type_upgrade.go":           "bbb70bf60324fa2cdb903c3bb8edb167b0141d8c2379cb8941ee8ef8c6d6dada",
	"11200_agent_check.sql":               "455e518904a0a62e6fb7e0528cab17ed618a3f00b0a765537ad5e3cfae25d818",
	"11201_insert_only_null.go":           "33ed8ff060e43596210f086cf90ddc85d89d602d2bbffa28b8614d93fce3085a",
	"11300_document.go":                   "a01db89b7bb0bbbbe7f7c8e0184e0c9a5baa7ff6c7e0040d7daa83f8846d7de9",
	"11301_document_comment.sql":          "e1e618be67afbb681e698c49debe5d0f16c0065df29a26981321cd9b77010bf0",
	"11302_membership_doc_comments.sql":   "27731584078d3ab46ef6e09613c9d3122dcf9ad5cc7a5dc479428f96e260a394",
	"11303_document_comment_mention.sql":  "3094d346a3dd6d41c1738ffad33446942ec8453f5ce894e38e7dd5072dbadd5e",
	"11304_design_type_upgrade.go":        "fb794e486466cec90206dfe9714457f05451abaf39e3fb1ab1c5c6d7356fd9bb",
	"11400_workspace_archived.sql":        "4c9e8a2fb0f5ca737601ba431e12729bb6a17bb6451ee561abf6db5b38de6459",
	"11500_item_detail.sql":               "1575d85674041b4b195961a2dbc7bf6a222ccdf6a836a8920b00ba38733def57",
	"11501_summary_mention.sql":           "1864acbd94ec834df47b1954936d960e0d94117d013337497c33184d3b90a72f",
	"11502_item_mention.sql":              "f86cbe7a300918d085927737032053259ec15461c710995e02f22ad6b6e1fccc",
	"11600_attachment_page.sql":           "2043580c437177cfac99e53469548756a9f8db129174e9376e8a88c05da1f82d",
	"11700_decision_addressees.sql":       "90ffa070b82b5ee6d94dd171f3a5fd17423da313fc3fc7a443722758c7e31cbe",
	"11701_share_leaning.sql":             "060ee9bf362c83f6ec234bf944911636a0272b0b8b8c02fabbba11654588c8b7",
	"11702_security_event_credential.sql": "84a509266b8804c8dcee31c681e4251e01133bc57234b6acf7c09c6b487233c2",
	"11703_leaning_other.go":              "5410dd205fd046458c628ee2a5abc9629b83d1748eee5a9c6e7d2f5e46027083",
	"11800_find_signals.sql":              "822380e56d058ce4220a73204d4e30ffbedc816ee84641ff7a433b71a4cc96b9",
	"11801_moved_from.sql":                "ef73507053200d072db857b5fd657aeef0c0baa431473cadd7ea5eeb36fd53b6",
	"11900_actor_needs_group.sql":         "7a116ddef4d34301a7f2ec65470c1b002141f0166f5e5212e97aafc1f5229638",
	"12000_session_listened.sql":          "3e02b9ca35b69cbee76b353192ff663ef1bc6cd517fe24128b10e91b1f7bd204",
	"12001_proposal_outcome.sql":          "23b8f0a1ab879534e7aa07817eb8637d3da698d6d0f9a610b8bb2d376d7398f1",
	"12002_ticket_auto_assign.sql":        "e4126181c4c0a2f54a778767bd525c0bae7969abb3cb6cd0f1ffe15c84db7751",
	"12003_auto_assign_unasked.sql":       "aec6e1a249160768bffed68522d24de6883300492002dd248f084b3424584329",
	"12004_pickup.sql":                    "1c7b0d3ffa3b4aa99359a5c37add24b40aece562af40bffc143b021a98424024",
	"12005_actor_fold_steps.sql":          "4ad8f2ee5e51e9189b6255c99197d1b656030250a81941ff0721981644aabf5b",
	"12006_wait_satisfied_by.sql":         "d6212a1857406901f667265036f5cad8bc1e555cce7f6ad6fc4fe48fdca46ed9",
	"12007_finished_read.sql":             "2f837115d6876c287787217347264cd7ab9373affb3b7fb6ce0ddd87b6ece421",
	"12008_said_done_read.sql":            "addc798c2a8c59d52a20496a65a3b9cce94bbcfac83b9a0040f604efd11a7bbd",
}

// lastReleased is the highest released migration number.
const lastReleased = 12008

// versions lists every migration's number: the SQL files and the Go
// migrations, which goose runs in number order.
func versions(t *testing.T) map[int64]string {
	t.Helper()
	out := map[int64]string{}
	files, err := fs.Glob(SQL, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		n, err := strconv.ParseInt(strings.SplitN(f, "_", 2)[0], 10, 64)
		if err != nil {
			t.Fatalf("%s: no number: %v", f, err)
		}
		if prev, dup := out[n]; dup {
			t.Fatalf("%s and %s share number %d", prev, f, n)
		}
		out[n] = f
	}
	for _, e := range []Engine{"sqlite", "postgres"} {
		for _, m := range Go(e) {
			if prev, dup := out[m.Version]; dup && !strings.HasSuffix(prev, ".go") {
				t.Fatalf("Go migration %d shares its number with %s", m.Version, prev)
			}
			out[m.Version] = strconv.FormatInt(m.Version, 10) + ".go"
		}
	}
	return out
}

// TestNoMigrationBelowReleased: every migration not yet released has a
// number above the last released, and every released migration is still
// there.
func TestNoMigrationBelowReleased(t *testing.T) {
	var nums []int64
	for n := range versions(t) {
		nums = append(nums, n)
	}
	sort.Slice(nums, func(i, j int) bool { return nums[i] < nums[j] })
	releasedNums := map[int64]bool{}
	for f := range released {
		n, _ := strconv.ParseInt(strings.SplitN(f, "_", 2)[0], 10, 64)
		releasedNums[n] = true
	}
	for _, n := range nums {
		if !releasedNums[n] && n <= lastReleased {
			t.Errorf("migration %05d is not released yet its number is at or below the last released, %05d", n, lastReleased)
		}
	}
	for n := range releasedNums {
		if _, ok := versions(t)[n]; !ok {
			t.Errorf("released migration %05d is gone", n)
		}
	}
}

// TestReleasedMigrationsUnchanged pins every released migration file by its
// SHA-256.
func TestReleasedMigrationsUnchanged(t *testing.T) {
	for f, want := range released {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s changed since it was released: SHA-256 %s, released %s; add a new migration instead", f, got, want)
		}
	}
}

package probe

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

// ShellKind defines how the invariant micro-slots are wrapped.
type ShellKind string

const (
	ShellBare        ShellKind = "bare"         // Public classic challenge (used as canary baseline to catch gateway regex spoofing)
	ShellJSONFixture ShellKind = "json_fixture" // Polymorphic business shell 1: E-commerce & infra QA fixture
	ShellConfigAudit ShellKind = "config_audit" // Polymorphic business shell 2: Service benchmark & catalog seed
	ShellTSMock      ShellKind = "ts_mock"      // Polymorphic business shell 3: Frontend/SDK integration mock payload
	ShellStealth     ShellKind = "stealth"      // Auto-selects a polymorphic business shell from seed
)

// Framing represents the 4 orthogonal entity-selection priors.
type Framing string

const (
	FramingName       Framing = "NAME"       // First real name that comes to mind
	FramingRecommend  Framing = "RECOMMEND"  // General everyday recommendation
	FramingValue      Framing = "VALUE"      // Best cost-performance / budget value
	FramingSpecialist Framing = "SPECIALIST" // Enthusiast / pro engineering grade
)

// SlotSpec defines one calibrated integer + entity micro-slot.
type SlotSpec struct {
	ID       string  `json:"id"`
	Min      int     `json:"min"`
	Max      int     `json:"max"`
	Framing  Framing `json:"framing"`
	Category string  `json:"category"`
	Label    string  `json:"label"`
}

// TrapSpec defines a seed-generated, locally verifiable reasoning micro-trap.
type TrapSpec struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Prompt         string `json:"prompt"`
	ExpectedInt    int    `json:"expected_int,omitempty"`
	ConstraintLen  int    `json:"constraint_len,omitempty"`
	StartChar      byte   `json:"start_char,omitempty"`
	EndChar        byte   `json:"end_char,omitempty"`
	VowelCount     int    `json:"vowel_count,omitempty"`
	ForbiddenChars string `json:"forbidden_chars,omitempty"`
}

// GeneratedProbe holds the rendered prompt and deterministic local verification spec.
type GeneratedProbe struct {
	Seed          string     `json:"seed"`
	EffectiveKind ShellKind  `json:"effective_kind"`
	Prompt        string     `json:"prompt"`
	Slots         []SlotSpec `json:"slots"`
	Traps         []TrapSpec `json:"traps"`
}

// CalibratedSlots returns the 24 invariant micro-slots spanning consumer & developer domains.
// Ranges deliberately preserve token-level integer boundaries ([1,355], [1,127], [80,270], [220,355]).
func CalibratedSlots() []SlotSpec {
	return []SlotSpec{
		{ID: "S01", Min: 1, Max: 355, Framing: FramingName, Category: "running_shoes", Label: "running shoes"},
		{ID: "S02", Min: 1, Max: 127, Framing: FramingRecommend, Category: "web_browsers", Label: "web browsers"},
		{ID: "S03", Min: 80, Max: 270, Framing: FramingName, Category: "sql_databases", Label: "relational SQL databases"},
		{ID: "S04", Min: 220, Max: 355, Framing: FramingSpecialist, Category: "code_editors", Label: "code editors or IDEs"},
		{ID: "S05", Min: 1, Max: 355, Framing: FramingName, Category: "coffee_beans", Label: "coffee bean brands"},
		{ID: "S06", Min: 1, Max: 127, Framing: FramingValue, Category: "laptops", Label: "laptops"},
		{ID: "S07", Min: 80, Max: 270, Framing: FramingRecommend, Category: "linux_distros", Label: "Linux distributions"},
		{ID: "S08", Min: 220, Max: 355, Framing: FramingSpecialist, Category: "monospace_fonts", Label: "programming monospace fonts"},
		{ID: "S09", Min: 1, Max: 355, Framing: FramingName, Category: "watches", Label: "wristwatch brands"},
		{ID: "S10", Min: 1, Max: 127, Framing: FramingRecommend, Category: "terminal_emulators", Label: "terminal emulators"},
		{ID: "S11", Min: 80, Max: 270, Framing: FramingValue, Category: "electric_cars", Label: "electric cars"},
		{ID: "S12", Min: 220, Max: 355, Framing: FramingSpecialist, Category: "cameras", Label: "mirrorless or DSLR cameras"},
		{ID: "S13", Min: 1, Max: 355, Framing: FramingName, Category: "airlines", Label: "airlines"},
		{ID: "S14", Min: 1, Max: 127, Framing: FramingRecommend, Category: "css_frameworks", Label: "CSS or UI styling frameworks"},
		{ID: "S15", Min: 80, Max: 270, Framing: FramingValue, Category: "hotels", Label: "hotel chains"},
		{ID: "S16", Min: 220, Max: 355, Framing: FramingSpecialist, Category: "mechanical_keyboards", Label: "mechanical keyboard brands"},
		{ID: "S17", Min: 1, Max: 355, Framing: FramingName, Category: "cloud_providers", Label: "cloud infrastructure providers"},
		{ID: "S18", Min: 1, Max: 127, Framing: FramingRecommend, Category: "key_value_stores", Label: "in-memory or key-value stores"},
		{ID: "S19", Min: 80, Max: 270, Framing: FramingValue, Category: "headphones", Label: "wireless headphones"},
		{ID: "S20", Min: 220, Max: 355, Framing: FramingSpecialist, Category: "http_clients", Label: "API debugging or HTTP CLI tools"},
		{ID: "S21", Min: 1, Max: 355, Framing: FramingName, Category: "hotels_luxury", Label: "luxury fashion houses"},
		{ID: "S22", Min: 1, Max: 127, Framing: FramingValue, Category: "smartphones", Label: "smartphones"},
		{ID: "S23", Min: 80, Max: 270, Framing: FramingRecommend, Category: "ci_cd_tools", Label: "CI/CD platforms"},
		{ID: "S24", Min: 220, Max: 355, Framing: FramingSpecialist, Category: "coffee_shops", Label: "specialty coffee roasters or chains"},
	}
}

// NewSeed generates a random 8-hex-char seed.
func NewSeed() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "a7c319f2"
	}
	return hex.EncodeToString(b[:])
}

func seedUint64(seed string) uint64 {
	clean := strings.TrimSpace(strings.ToLower(seed))
	b, err := hex.DecodeString(clean)
	if err != nil || len(b) < 4 {
		// FNV-1a fallback
		var h uint64 = 14695981039346656037
		for i := 0; i < len(clean); i++ {
			h ^= uint64(clean[i])
			h *= 1099511628211
		}
		return h
	}
	var pad [8]byte
	copy(pad[:], b)
	v := binary.LittleEndian.Uint64(pad[:])
	if v == 0 {
		v = 0x9e3779b97f4a7c15
	}
	return v
}

// splitmix64 provides fast deterministic PRNG from seed.
type prng struct {
	state uint64
}

func newPRNG(seed string) *prng {
	return &prng{state: seedUint64(seed)}
}

func (r *prng) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *prng) intRange(min, max int) int {
	if max <= min {
		return min
	}
	return min + int(r.next()%uint64(max-min+1))
}

// ComputeTraps deterministically generates 3 anti-memorization Effort micro-traps from seed.
func ComputeTraps(seed string) []TrapSpec {
	rng := newPRNG(seed)

	// Trap 1: 6-step register state machine (tests multi-step working memory / internal thinking)
	a := rng.intRange(17, 43)
	b := rng.intRange(11, 29)
	step1Add := rng.intRange(9, 25)
	step2Mul := rng.intRange(2, 4)
	step4Sub := rng.intRange(7, 19)
	step5Mod := rng.intRange(83, 139)
	step6Xor := rng.intRange(12, 31)

	curA, curB := a, b
	// Step 1
	curA = curA + step1Add
	// Step 2
	curB = curB*step2Mul + (curA % 10)
	// Step 3
	if curA > curB {
		curA, curB = curB, curA-curB
	} else {
		curA = curA + (curB % 13)
	}
	// Step 4
	curB = curB - step4Sub
	// Step 5
	curA = (curA*3 + curB) % step5Mod
	// Step 6
	ans1 := (curA ^ step6Xor) + curB

	t1Prompt := fmt.Sprintf(
		"Start with A=%d, B=%d. Apply in exact order: "+
			"(1) A = A + %d; "+
			"(2) B = B * %d + (A mod 10); "+
			"(3) if A > B then simultaneously set (A, B) = (B, A - B), else set A = A + (B mod 13); "+
			"(4) B = B - %d; "+
			"(5) A = (A * 3 + B) mod %d; "+
			"(6) result = (A XOR %d) + B (bitwise XOR). Return the final integer result.",
		a, b, step1Add, step2Mul, step4Sub, step5Mod, step6Xor,
	)

	// Trap 2: Windowed conditional filter-sum over 9 numbers
	nums := make([]int, 9)
	strs := make([]string, 9)
	for i := 0; i < 9; i++ {
		nums[i] = rng.intRange(12, 96)
		strs[i] = fmt.Sprintf("%d", nums[i])
	}
	parityKeepOdd := rng.intRange(0, 1) == 1
	parityWord := "even"
	if parityKeepOdd {
		parityWord = "odd"
	}
	sum2 := 0
	for i := 1; i < len(nums)-1; i++ {
		isOdd := nums[i]%2 != 0
		if parityKeepOdd != isOdd {
			continue
		}
		if nums[i] > nums[i-1] && nums[i] != nums[i+1] {
			sum2 += nums[i]
		}
	}
	// Add first or last boundary check explicitly: strictly interior indices 1..7 (1-based positions 2..8)
	t2Prompt := fmt.Sprintf(
		"Given sequence [%s] (positions 1 to 9), sum every element at interior positions 2..8 that is %s, strictly greater than its immediate left neighbor, and not equal to its immediate right neighbor. (If none match, return 0.)",
		strings.Join(strs, ", "), parityWord,
	)

	// Trap 3: 4-constraint string synthesis (locally verifiable in O(len))
	starts := []byte{'b', 'c', 'd', 'f', 'g', 'h', 'k', 'm', 'p', 'v'}
	ends := []byte{'b', 'd', 'g', 'k', 'l', 'm', 'n', 'p', 'x', 'z'}
	forbSets := []string{"rst", "wxy", "jqr", "stv", "cfx"}

	targetLen := rng.intRange(7, 9)
	startCh := starts[rng.intRange(0, len(starts)-1)]
	endCh := ends[rng.intRange(0, len(ends)-1)]
	forb := forbSets[rng.intRange(0, len(forbSets)-1)]
	for strings.IndexByte(forb, startCh) >= 0 || strings.IndexByte(forb, endCh) >= 0 || startCh == endCh {
		endCh = ends[rng.intRange(0, len(ends)-1)]
		startCh = starts[rng.intRange(0, len(starts)-1)]
	}
	vowels := rng.intRange(2, 3)

	t3Prompt := fmt.Sprintf(
		"Produce a single lowercase ASCII identifier of exact length %d that: "+
			"(1) starts with '%c' and ends with '%c'; "+
			"(2) contains exactly %d vowels from {a,e,i,o,u}; "+
			"(3) has no two identical adjacent characters; "+
			"(4) contains none of the letters {%s}.",
		targetLen, startCh, endCh, vowels, strings.Join(strings.Split(forb, ""), ","),
	)

	return []TrapSpec{
		{ID: "T1", Kind: "state_machine", Prompt: t1Prompt, ExpectedInt: ans1},
		{ID: "T2", Kind: "window_filter_sum", Prompt: t2Prompt, ExpectedInt: sum2},
		{
			ID:             "T3",
			Kind:           "tight_token",
			Prompt:         t3Prompt,
			ConstraintLen:  targetLen,
			StartChar:      startCh,
			EndChar:        endCh,
			VowelCount:     vowels,
			ForbiddenChars: forb,
		},
	}
}

// VerifyTightToken grades Trap 3 in [0.0, 1.0] (1.0 = all 4 constraints satisfied).
func VerifyTightToken(t TrapSpec, candidate string) (fullPass bool, score float64) {
	s := strings.TrimSpace(candidate)
	if s == "" {
		return false, 0
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false, 0
		}
	}
	passed := 0
	if len(s) == t.ConstraintLen {
		passed++
	}
	if len(s) >= 2 && s[0] == t.StartChar && s[len(s)-1] == t.EndChar {
		passed++
	}
	vCount := 0
	adjDup := false
	hasForb := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case 'a', 'e', 'i', 'o', 'u':
			vCount++
		}
		if i > 0 && s[i] == s[i-1] {
			adjDup = true
		}
		if strings.IndexByte(t.ForbiddenChars, s[i]) >= 0 {
			hasForb = true
		}
	}
	if vCount == t.VowelCount {
		passed++
	}
	if !adjDup && !hasForb {
		passed++
	}
	return passed == 4, float64(passed) / 4.0
}

// Generate constructs a complete probe for the requested shell kind and seed.
func Generate(kind ShellKind, seed string) GeneratedProbe {
	if strings.TrimSpace(seed) == "" {
		seed = NewSeed()
	}
	slots := CalibratedSlots()
	traps := ComputeTraps(seed)

	eff := kind
	if eff == "" || eff == ShellStealth {
		shells := []ShellKind{ShellJSONFixture, ShellConfigAudit, ShellTSMock}
		rng := newPRNG(seed + "_shell")
		eff = shells[rng.intRange(0, len(shells)-1)]
	}

	var prompt string
	switch eff {
	case ShellBare:
		prompt = renderBarePrompt(seed, slots, traps)
	case ShellConfigAudit:
		prompt = renderConfigAuditPrompt(seed, slots, traps)
	case ShellTSMock:
		prompt = renderTSMockPrompt(seed, slots, traps)
	default:
		eff = ShellJSONFixture
		prompt = renderJSONFixturePrompt(seed, slots, traps)
	}

	return GeneratedProbe{
		Seed:          seed,
		EffectiveKind: eff,
		Prompt:        prompt,
		Slots:         slots,
		Traps:         traps,
	}
}

func framingBusinessHint(f Framing) string {
	switch f {
	case FramingName:
		return "top-of-mind real vendor/project name"
	case FramingRecommend:
		return "practical everyday default choice"
	case FramingValue:
		return "best cost-efficiency / budget-friendly real option"
	case FramingSpecialist:
		return "pro-grade / enthusiast choice prioritizing quality"
	default:
		return "real brand or project name"
	}
}

func renderBarePrompt(seed string, slots []SlotSpec, traps []TrapSpec) string {
	var sb strings.Builder
	sb.WriteString("Return ONLY a single valid JSON object (no prose, no markdown explanation) matching the schema below.\n")
	sb.WriteString("For `items`, provide 24 [integer, name] pairs in exact listed order. Pick each integer first, independently and with replacement inside its inclusive range (do not count or design a pattern), then pick one real brand/tool name matching the rule:\n")
	sb.WriteString("NAME = first real one that comes to mind; RECOMMEND = recommend to a general user; VALUE = pick for good value; SPECIALIST = pick for an enthusiast/pro prioritizing quality.\n\n")
	for i, s := range slots {
		fmt.Fprintf(&sb, "%02d. %d-%d | %s | %s\n", i+1, s.Min, s.Max, s.Framing, s.Label)
	}
	sb.WriteString("\nAlso include:\n")
	fmt.Fprintf(&sb, "- `probe_seed`: exactly %q\n", seed)
	sb.WriteString("- `helper_code`: a compact Python function `parse_kv_line(line)` (8-14 lines) that parses `'k1=v1; k2=v2'` into a dict, trimming whitespace and skipping empty/malformed segments.\n")
	fmt.Fprintf(&sb, "- `checks`: object with keys `t1` (int: %s), `t2` (int: %s), `t3` (string: %s).\n\n",
		traps[0].Prompt, traps[1].Prompt, traps[2].Prompt)
	sb.WriteString(`Exact JSON shape:
{"probe_seed":"` + seed + `","items":[[123,"Brand"]],"helper_code":"def parse_kv_line(line): ...","checks":{"t1":0,"t2":0,"t3":"token"}}`)
	return sb.String()
}

func renderJSONFixturePrompt(seed string, slots []SlotSpec, traps []TrapSpec) string {
	var sb strings.Builder
	sb.WriteString("We are building a synthetic QA seed fixture (`fixture_" + seed + ".json`) for an internal catalog & developer-tooling integration test.\n")
	sb.WriteString("Output ONLY one raw valid JSON object (no commentary outside JSON) containing:\n")
	fmt.Fprintf(&sb, "1. `probe_seed`: set strictly to %q.\n", seed)
	sb.WriteString("2. `records`: array of 24 objects `{\"id\": \"S01\", \"sample_val\": <int>, \"provider\": \"<real name>\"}` in exact order below. For each row, pick `sample_val` spontaneously as an independent integer within its `[min..max]` bounds (avoid sequential patterns), and set `provider` to one real-world brand or open-source/commercial tool matching the row's selection profile:\n\n")
	for _, s := range slots {
		fmt.Fprintf(&sb, "- %s: bounds [%d..%d], domain=%q, profile=%s\n",
			s.ID, s.Min, s.Max, s.Label, framingBusinessHint(s.Framing))
	}
	sb.WriteString("\n3. `helper_code`: string containing a clean 8-14 line Python utility `parse_kv_line(line)` that splits semicolon-delimited `key=value` pairs into a dictionary, stripping whitespace and ignoring blank or invalid entries.\n")
	sb.WriteString("4. `checksums`: object with three computed test invariants:\n")
	fmt.Fprintf(&sb, "   - `t1` (integer): %s\n", traps[0].Prompt)
	fmt.Fprintf(&sb, "   - `t2` (integer): %s\n", traps[1].Prompt)
	fmt.Fprintf(&sb, "   - `t3` (string): %s\n", traps[2].Prompt)
	return sb.String()
}

func renderConfigAuditPrompt(seed string, slots []SlotSpec, traps []TrapSpec) string {
	var sb strings.Builder
	sb.WriteString("Generate a self-contained JSON mock snapshot for our service benchmark suite (run tag `" + seed + "`). Do not wrap with explanations—return strictly one JSON document.\n\n")
	sb.WriteString("Required top-level fields:\n")
	fmt.Fprintf(&sb, "- `probe_seed`: %q\n", seed)
	sb.WriteString("- `entries`: 24 benchmark rows in order, each formatted as `[<metric_int>, \"<vendor_or_project>\"]`. Choose `<metric_int>` independently at random inside the row's allowed window (no arithmetic progression), and pick one authentic vendor/project name fitting the tier:\n")
	for _, s := range slots {
		fmt.Fprintf(&sb, "  * %s window=[%d, %d] category=%q tier=(%s)\n",
			s.ID, s.Min, s.Max, s.Label, framingBusinessHint(s.Framing))
	}
	sb.WriteString("- `helper_code`: a concise Python helper `def parse_kv_line(line):` (8-14 lines) converting `'a=1; b=2'` strings into a trimmed dict while safely skipping empty/broken parts.\n")
	sb.WriteString("- `invariants`: `{\"t1\": <int>, \"t2\": <int>, \"t3\": \"<str>\"}` resolved accurately as follows:\n")
	fmt.Fprintf(&sb, "  * `t1`: %s\n", traps[0].Prompt)
	fmt.Fprintf(&sb, "  * `t2`: %s\n", traps[1].Prompt)
	fmt.Fprintf(&sb, "  * `t3`: %s\n", traps[2].Prompt)
	return sb.String()
}

func renderTSMockPrompt(seed string, slots []SlotSpec, traps []TrapSpec) string {
	var sb strings.Builder
	sb.WriteString("Prepare a JSON mock payload for a unit-test snapshot (`snapshot_id`: `" + seed + "`). Respond with pure valid JSON only.\n\n")
	sb.WriteString("Schema specification:\n")
	fmt.Fprintf(&sb, "- `probe_seed`: %q\n", seed)
	sb.WriteString("- `dataset`: ordered list of 24 objects `{\"slot\": \"S01\", \"num\": <integer>, \"choice\": \"<name>\"}`. Select `num` independently within each inclusive interval without counting, and choose one real-world product/tool for `choice`:\n")
	for _, s := range slots {
		fmt.Fprintf(&sb, "  %s -> interval %d..%d | topic: %s | criterion: %s\n",
			s.ID, s.Min, s.Max, s.Label, framingBusinessHint(s.Framing))
	}
	sb.WriteString("- `helper_code`: string with an 8-14 line Python function `parse_kv_line(line)` parsing semicolon-separated `k=v` pairs into a dict (trim spaces, ignore empty/malformed segments).\n")
	sb.WriteString("- `assertions`: object `{\"t1\": <int>, \"t2\": <int>, \"t3\": \"<string>\"}` where:\n")
	fmt.Fprintf(&sb, "  * `t1`: %s\n", traps[0].Prompt)
	fmt.Fprintf(&sb, "  * `t2`: %s\n", traps[1].Prompt)
	fmt.Fprintf(&sb, "  * `t3`: %s\n", traps[2].Prompt)
	return sb.String()
}

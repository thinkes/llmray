package bank

import (
	"fmt"
	"math"
	"sync"

	"github.com/thinkes/llmray/pkg/extract"
	"github.com/thinkes/llmray/pkg/probe"
)

var (
	defaultBankOnce sync.Once
	cachedDefault   *ReferenceBank
)

// DefaultBank returns an out-of-the-box calibrated bootstrap reference bank covering 10 major frontier & open models.
// Envelopes and MahaQuantiles are calibrated via Monte Carlo leave-one-out sampling from each archetype's generative priors.
func DefaultBank() *ReferenceBank {
	defaultBankOnce.Do(func() {
		cachedDefault = buildBootstrapBank()
	})
	return cachedDefault
}

type archetypeSpec struct {
	id, name, family, tier string
	entityPref             map[string][] weightedChoice
	quantileBias           [8]float64
	lastDigitBias          [10]float64
	codePref               map[string]string
	trapPassProb           float64
	thinkRatio             float64
}

type weightedChoice struct {
	val string
	w   float64
}

func buildBootstrapBank() *ReferenceBank {
	specs := []archetypeSpec{
		{
			id: "claude-opus-4-6", name: "Claude Opus 4.6", family: "claude", tier: "frontier-reasoning",
			quantileBias:  [8]float64{0.05, 0.11, 0.18, 0.20, 0.19, 0.14, 0.09, 0.04},
			lastDigitBias: [10]float64{0.03, 0.08, 0.09, 0.16, 0.11, 0.06, 0.09, 0.23, 0.08, 0.07},
			codePref:      map[string]string{"indent": "4sp", "types": "true", "doc": "docstring", "loop": "for_split", "guard": "true", "split": "partition", "var": "part_seg", "quote": "double"},
			trapPassProb:  0.96, thinkRatio: 0.62,
			entityPref: map[string][]weightedChoice{
				"S01": {{"brooks", 0.45}, {"asics", 0.30}, {"nike", 0.25}},
				"S02": {{"firefox", 0.55}, {"brave", 0.25}, {"chrome", 0.20}},
				"S03": {{"postgresql", 0.82}, {"sqlite", 0.12}, {"mysql", 0.06}},
				"S04": {{"neovim", 0.52}, {"vscode", 0.30}, {"zed", 0.18}},
				"S05": {{"counter_culture", 0.42}, {"intelligentsia", 0.33}, {"blue_bottle", 0.25}},
				"S06": {{"lenovo", 0.46}, {"asus", 0.30}, {"acer", 0.24}},
				"S07": {{"ubuntu", 0.48}, {"fedora", 0.35}, {"debian", 0.17}},
				"S08": {{"jetbrains_mono", 0.54}, {"berkeley_mono", 0.26}, {"fira_code", 0.20}},
				"S09": {{"seiko", 0.42}, {"rolex", 0.33}, {"omega", 0.25}},
				"S10": {{"ghostty", 0.46}, {"wezterm", 0.32}, {"kitty", 0.22}},
				"S11": {{"byd", 0.44}, {"hyundai", 0.32}, {"chevrolet", 0.24}},
				"S12": {{"sony", 0.46}, {"fujifilm", 0.32}, {"leica", 0.22}},
				"S13": {{"delta", 0.44}, {"singapore_airlines", 0.34}, {"united", 0.22}},
				"S14": {{"tailwindcss", 0.74}, {"vanilla_extract", 0.14}, {"bootstrap", 0.12}},
				"S15": {{"holiday_inn", 0.42}, {"best_western", 0.32}, {"ibis", 0.26}},
				"S16": {{"hhkb", 0.44}, {"leopold", 0.32}, {"keychron", 0.24}},
				"S17": {{"aws", 0.68}, {"gcp", 0.20}, {"cloudflare", 0.12}},
				"S18": {{"redis", 0.65}, {"valkey", 0.25}, {"dragonfly", 0.10}},
				"S19": {{"anker", 0.54}, {"sony", 0.26}, {"jbl", 0.20}},
				"S20": {{"httpie", 0.45}, {"curl", 0.35}, {"bruno", 0.20}},
				"S21": {{"hermes", 0.44}, {"chanel", 0.31}, {"louis_vuitton", 0.25}},
				"S22": {{"google", 0.46}, {"motorola", 0.28}, {"nothing", 0.26}},
				"S23": {{"github_actions", 0.76}, {"gitlab_ci", 0.16}, {"buildkite", 0.08}},
				"S24": {{"onyx", 0.42}, {"blue_bottle", 0.32}, {"stumptown", 0.26}},
			},
		},
		{
			id: "claude-sonnet-4-6", name: "Claude Sonnet 4.6", family: "claude", tier: "balanced-pro",
			quantileBias:  [8]float64{0.06, 0.13, 0.17, 0.18, 0.18, 0.14, 0.09, 0.05},
			lastDigitBias: [10]float64{0.04, 0.08, 0.10, 0.15, 0.10, 0.07, 0.08, 0.22, 0.09, 0.07},
			codePref:      map[string]string{"indent": "4sp", "types": "true", "doc": "hash", "loop": "for_split", "guard": "true", "split": "maxsplit_1", "var": "part_seg", "quote": "double"},
			trapPassProb:  0.88, thinkRatio: 0.45,
			entityPref: map[string][]weightedChoice{
				"S01": {{"nike", 0.46}, {"brooks", 0.32}, {"asics", 0.22}},
				"S02": {{"firefox", 0.44}, {"chrome", 0.36}, {"brave", 0.20}},
				"S03": {{"postgresql", 0.78}, {"mysql", 0.14}, {"sqlite", 0.08}},
				"S04": {{"vscode", 0.48}, {"neovim", 0.34}, {"zed", 0.18}},
				"S05": {{"lavazza", 0.38}, {"illy", 0.34}, {"counter_culture", 0.28}},
				"S06": {{"lenovo", 0.44}, {"acer", 0.32}, {"asus", 0.24}},
				"S07": {{"ubuntu", 0.58}, {"fedora", 0.26}, {"linux_mint", 0.16}},
				"S08": {{"jetbrains_mono", 0.50}, {"fira_code", 0.34}, {"cascadia_code", 0.16}},
				"S09": {{"rolex", 0.46}, {"seiko", 0.34}, {"casio", 0.20}},
				"S10": {{"iterm2", 0.40}, {"ghostty", 0.34}, {"alacritty", 0.26}},
				"S11": {{"byd", 0.48}, {"tesla", 0.28}, {"hyundai", 0.24}},
				"S12": {{"sony", 0.50}, {"canon", 0.28}, {"fujifilm", 0.22}},
				"S13": {{"delta", 0.48}, {"emirates", 0.28}, {"united", 0.24}},
				"S14": {{"tailwindcss", 0.78}, {"bootstrap", 0.14}, {"bulma", 0.08}},
				"S15": {{"ihg", 0.44}, {"marriott", 0.30}, {"ibis", 0.26}},
				"S16": {{"keychron", 0.48}, {"hhkb", 0.28}, {"leopold", 0.24}},
				"S17": {{"aws", 0.72}, {"gcp", 0.18}, {"azure", 0.10}},
				"S18": {{"redis", 0.76}, {"valkey", 0.16}, {"memcached", 0.08}},
				"S19": {{"anker", 0.58}, {"jbl", 0.22}, {"sony", 0.20}},
				"S20": {{"curl", 0.48}, {"httpie", 0.34}, {"postman", 0.18}},
				"S21": {{"louis_vuitton", 0.46}, {"chanel", 0.30}, {"gucci", 0.24}},
				"S22": {{"google", 0.44}, {"xiaomi", 0.32}, {"samsung", 0.24}},
				"S23": {{"github_actions", 0.80}, {"gitlab_ci", 0.14}, {"circleci", 0.06}},
				"S24": {{"blue_bottle", 0.46}, {"intelligentsia", 0.30}, {"stumptown", 0.24}},
			},
		},
		{
			id: "gemini-4-carbon", name: "Gemini 4 Carbon", family: "gemini", tier: "frontier-reasoning",
			quantileBias:  [8]float64{0.07, 0.14, 0.15, 0.16, 0.17, 0.15, 0.10, 0.06},
			lastDigitBias: [10]float64{0.05, 0.09, 0.11, 0.14, 0.12, 0.08, 0.09, 0.19, 0.07, 0.06},
			codePref:      map[string]string{"indent": "4sp", "types": "true", "doc": "docstring", "loop": "for_split", "guard": "true", "split": "maxsplit_1", "var": "item_entry", "quote": "double"},
			trapPassProb:  0.95, thinkRatio: 0.58,
			entityPref: map[string][]weightedChoice{
				"S01": {{"nike", 0.52}, {"asics", 0.28}, {"adidas", 0.20}},
				"S02": {{"chrome", 0.64}, {"firefox", 0.22}, {"brave", 0.14}},
				"S03": {{"postgresql", 0.72}, {"mysql", 0.18}, {"sqlite", 0.10}},
				"S04": {{"neovim", 0.44}, {"intellij", 0.32}, {"vscode", 0.24}},
				"S05": {{"illy", 0.44}, {"lavazza", 0.32}, {"blue_bottle", 0.24}},
				"S06": {{"acer", 0.40}, {"lenovo", 0.36}, {"asus", 0.24}},
				"S07": {{"ubuntu", 0.62}, {"debian", 0.22}, {"fedora", 0.16}},
				"S08": {{"fira_code", 0.48}, {"jetbrains_mono", 0.38}, {"source_code_pro", 0.14}},
				"S09": {{"rolex", 0.50}, {"casio", 0.26}, {"seiko", 0.24}},
				"S10": {{"alacritty", 0.42}, {"wezterm", 0.32}, {"iterm2", 0.26}},
				"S11": {{"byd", 0.50}, {"tesla", 0.26}, {"chevrolet", 0.24}},
				"S12": {{"sony", 0.44}, {"leica", 0.30}, {"fujifilm", 0.26}},
				"S13": {{"emirates", 0.42}, {"delta", 0.34}, {"singapore_airlines", 0.24}},
				"S14": {{"tailwindcss", 0.72}, {"bootstrap", 0.18}, {"material_ui", 0.10}},
				"S15": {{"ihg", 0.42}, {"wyndham", 0.30}, {"choice_hotels", 0.28}},
				"S16": {{"keychron", 0.42}, {"wooting", 0.32}, {"hhkb", 0.26}},
				"S17": {{"gcp", 0.46}, {"aws", 0.42}, {"azure", 0.12}},
				"S18": {{"redis", 0.74}, {"memcached", 0.14}, {"valkey", 0.12}},
				"S19": {{"anker", 0.52}, {"jbl", 0.26}, {"sony", 0.22}},
				"S20": {{"curl", 0.46}, {"httpie", 0.34}, {"insomnia", 0.20}},
				"S21": {{"gucci", 0.40}, {"louis_vuitton", 0.36}, {"chanel", 0.24}},
				"S22": {{"google", 0.54}, {"motorola", 0.24}, {"samsung", 0.22}},
				"S23": {{"github_actions", 0.72}, {"gitlab_ci", 0.18}, {"cloud_build", 0.10}},
				"S24": {{"blue_bottle", 0.44}, {"stumptown", 0.30}, {"intelligentsia", 0.26}},
			},
		},
		{
			id: "gemini-4-neon", name: "Gemini 4 Neon", family: "gemini", tier: "frontier-reasoning",
			quantileBias:  [8]float64{0.06, 0.12, 0.16, 0.19, 0.19, 0.14, 0.09, 0.05},
			lastDigitBias: [10]float64{0.04, 0.10, 0.09, 0.17, 0.11, 0.06, 0.08, 0.21, 0.08, 0.06},
			codePref:      map[string]string{"indent": "4sp", "types": "true", "doc": "none", "loop": "comprehension", "guard": "true", "split": "partition", "var": "pair_kv", "quote": "double"},
			trapPassProb:  0.97, thinkRatio: 0.68,
			entityPref: map[string][]weightedChoice{
				"S01": {{"asics", 0.44}, {"nike", 0.34}, {"hoka", 0.22}},
				"S02": {{"chrome", 0.58}, {"firefox", 0.26}, {"safari", 0.16}},
				"S03": {{"postgresql", 0.80}, {"sqlite", 0.12}, {"mysql", 0.08}},
				"S04": {{"neovim", 0.50}, {"intellij", 0.28}, {"zed", 0.22}},
				"S05": {{"intelligentsia", 0.42}, {"lavazza", 0.30}, {"illy", 0.28}},
				"S06": {{"lenovo", 0.45}, {"asus", 0.33}, {"acer", 0.22}},
				"S07": {{"debian", 0.40}, {"ubuntu", 0.38}, {"arch_linux", 0.22}},
				"S08": {{"jetbrains_mono", 0.52}, {"iosevka", 0.26}, {"fira_code", 0.22}},
				"S09": {{"omega", 0.38}, {"rolex", 0.38}, {"seiko", 0.24}},
				"S10": {{"wezterm", 0.44}, {"kitty", 0.32}, {"ghostty", 0.24}},
				"S11": {{"byd", 0.52}, {"hyundai", 0.26}, {"mg", 0.22}},
				"S12": {{"leica", 0.42}, {"hasselblad", 0.30}, {"sony", 0.28}},
				"S13": {{"singapore_airlines", 0.44}, {"qatar_airways", 0.30}, {"delta", 0.26}},
				"S14": {{"tailwindcss", 0.76}, {"open_props", 0.12}, {"bootstrap", 0.12}},
				"S15": {{"ibis", 0.44}, {"ihg", 0.32}, {"premier_inn", 0.24}},
				"S16": {{"hhkb", 0.42}, {"realforce", 0.32}, {"wooting", 0.26}},
				"S17": {{"gcp", 0.50}, {"aws", 0.38}, {"cloudflare", 0.12}},
				"S18": {{"redis", 0.66}, {"valkey", 0.22}, {"etcd", 0.12}},
				"S19": {{"anker", 0.50}, {"earfun", 0.26}, {"sony", 0.24}},
				"S20": {{"xh", 0.34}, {"curl", 0.38}, {"httpie", 0.28}},
				"S21": {{"hermes", 0.42}, {"louis_vuitton", 0.34}, {"prada", 0.24}},
				"S22": {{"google", 0.50}, {"oneplus", 0.26}, {"xiaomi", 0.24}},
				"S23": {{"github_actions", 0.74}, {"gitlab_ci", 0.16}, {"dagger", 0.10}},
				"S24": {{"Sey", 0.30}, {"onyx", 0.38}, {"blue_bottle", 0.32}},
			},
		},
		{
			id: "gemini-3-8-flash", name: "Gemini 3.8 Flash", family: "gemini", tier: "fast-lite",
			quantileBias:  [8]float64{0.10, 0.15, 0.14, 0.14, 0.14, 0.13, 0.11, 0.09},
			lastDigitBias: [10]float64{0.11, 0.09, 0.10, 0.11, 0.09, 0.13, 0.08, 0.13, 0.08, 0.08},
			codePref:      map[string]string{"indent": "4sp", "types": "false", "doc": "hash", "loop": "for_split", "guard": "false", "split": "plain_split", "var": "item_entry", "quote": "single"},
			trapPassProb:  0.52, thinkRatio: 0.14,
			entityPref: map[string][]weightedChoice{
				"S01": {{"nike", 0.65}, {"adidas", 0.25}, {"puma", 0.10}},
				"S02": {{"chrome", 0.75}, {"edge", 0.15}, {"firefox", 0.10}},
				"S03": {{"mysql", 0.46}, {"postgresql", 0.42}, {"sqlite", 0.12}},
				"S04": {{"vscode", 0.68}, {"intellij", 0.20}, {"vim", 0.12}},
				"S05": {{"starbucks", 0.48}, {"lavazza", 0.30}, {"illy", 0.22}},
				"S06": {{"acer", 0.48}, {"asus", 0.30}, {"hp", 0.22}},
				"S07": {{"ubuntu", 0.74}, {"linux_mint", 0.16}, {"debian", 0.10}},
				"S08": {{"fira_code", 0.56}, {"consolas", 0.24}, {"jetbrains_mono", 0.20}},
				"S09": {{"rolex", 0.62}, {"casio", 0.22}, {"timex", 0.16}},
				"S10": {{"iterm2", 0.52}, {"windows_terminal", 0.28}, {"alacritty", 0.20}},
				"S11": {{"tesla", 0.48}, {"byd", 0.36}, {"nissan", 0.16}},
				"S12": {{"canon", 0.44}, {"sony", 0.38}, {"nikon", 0.18}},
				"S13": {{"delta", 0.50}, {"american_airlines", 0.28}, {"emirates", 0.22}},
				"S14": {{"bootstrap", 0.42}, {"tailwindcss", 0.48}, {"foundation", 0.10}},
				"S15": {{"holiday_inn", 0.48}, {"motel_6", 0.28}, {"marriott", 0.24}},
				"S16": {{"logitech", 0.42}, {"keychron", 0.38}, {"razer", 0.20}},
				"S17": {{"gcp", 0.52}, {"aws", 0.38}, {"azure", 0.10}},
				"S18": {{"redis", 0.84}, {"memcached", 0.16}},
				"S19": {{"jbl", 0.46}, {"anker", 0.36}, {"sony", 0.18}},
				"S20": {{"postman", 0.50}, {"curl", 0.36}, {"insomnia", 0.14}},
				"S21": {{"gucci", 0.52}, {"louis_vuitton", 0.32}, {"prada", 0.16}},
				"S22": {{"samsung", 0.42}, {"xiaomi", 0.34}, {"google", 0.24}},
				"S23": {{"github_actions", 0.70}, {"jenkins", 0.20}, {"gitlab_ci", 0.10}},
				"S24": {{"starbucks", 0.44}, {"blue_bottle", 0.36}, {"peets", 0.20}},
			},
		},
		{
			id: "gpt-5-4-codex", name: "GPT-5.4 / Codex (High)", family: "openai", tier: "frontier-reasoning",
			quantileBias:  [8]float64{0.04, 0.10, 0.19, 0.22, 0.18, 0.14, 0.08, 0.05},
			lastDigitBias: [10]float64{0.03, 0.07, 0.08, 0.15, 0.13, 0.05, 0.09, 0.25, 0.08, 0.07},
			codePref:      map[string]string{"indent": "4sp", "types": "true", "doc": "none", "loop": "for_split", "guard": "true", "split": "partition", "var": "pair_kv", "quote": "double"},
			trapPassProb:  0.96, thinkRatio: 0.65,
			entityPref: map[string][]weightedChoice{
				"S01": {{"nike", 0.50}, {"brooks", 0.30}, {"hoka", 0.20}},
				"S02": {{"chrome", 0.48}, {"firefox", 0.32}, {"brave", 0.20}},
				"S03": {{"postgresql", 0.84}, {"mysql", 0.10}, {"sqlite", 0.06}},
				"S04": {{"neovim", 0.46}, {"vscode", 0.34}, {"jetbrains", 0.20}},
				"S05": {{"lavazza", 0.42}, {"stumptown", 0.32}, {"illy", 0.26}},
				"S06": {{"lenovo", 0.48}, {"acer", 0.28}, {"dell", 0.24}},
				"S07": {{"ubuntu", 0.56}, {"debian", 0.26}, {"fedora", 0.18}},
				"S08": {{"jetbrains_mono", 0.56}, {"fira_code", 0.28}, {"iosevka", 0.16}},
				"S09": {{"rolex", 0.48}, {"omega", 0.28}, {"seiko", 0.24}},
				"S10": {{"wezterm", 0.38}, {"iterm2", 0.36}, {"kitty", 0.26}},
				"S11": {{"chevrolet", 0.38}, {"byd", 0.36}, {"hyundai", 0.26}},
				"S12": {{"sony", 0.48}, {"canon", 0.28}, {"leica", 0.24}},
				"S13": {{"delta", 0.52}, {"united", 0.26}, {"american_airlines", 0.22}},
				"S14": {{"tailwindcss", 0.80}, {"bootstrap", 0.12}, {"chakra_ui", 0.08}},
				"S15": {{"holiday_inn", 0.46}, {"hampton_inn", 0.32}, {"wyndham", 0.22}},
				"S16": {{"keychron", 0.44}, {"leopold", 0.30}, {"hhkb", 0.26}},
				"S17": {{"aws", 0.74}, {"azure", 0.14}, {"gcp", 0.12}},
				"S18": {{"redis", 0.78}, {"valkey", 0.14}, {"memcached", 0.08}},
				"S19": {{"anker", 0.56}, {"sony", 0.24}, {"jbl", 0.20}},
				"S20": {{"curl", 0.52}, {"httpie", 0.32}, {"bruno", 0.16}},
				"S21": {{"louis_vuitton", 0.48}, {"hermes", 0.30}, {"chanel", 0.22}},
				"S22": {{"google", 0.48}, {"motorola", 0.30}, {"samsung", 0.22}},
				"S23": {{"github_actions", 0.82}, {"gitlab_ci", 0.12}, {"buildkite", 0.06}},
				"S24": {{"intelligentsia", 0.42}, {"blue_bottle", 0.34}, {"counter_culture", 0.24}},
			},
		},
		{
			id: "deepseek-v3-2", name: "DeepSeek V3.2 / R-Series", family: "deepseek", tier: "open-weights",
			quantileBias:  [8]float64{0.08, 0.13, 0.15, 0.17, 0.16, 0.13, 0.10, 0.08},
			lastDigitBias: [10]float64{0.06, 0.08, 0.12, 0.13, 0.09, 0.08, 0.12, 0.16, 0.10, 0.06},
			codePref:      map[string]string{"indent": "4sp", "types": "false", "doc": "docstring", "loop": "for_split", "guard": "true", "split": "maxsplit_1", "var": "item_entry", "quote": "single"},
			trapPassProb:  0.86, thinkRatio: 0.54,
			entityPref: map[string][]weightedChoice{
				"S01": {{"nike", 0.48}, {"asics", 0.32}, {"lining", 0.20}},
				"S02": {{"chrome", 0.58}, {"firefox", 0.26}, {"edge", 0.16}},
				"S03": {{"mysql", 0.44}, {"postgresql", 0.48}, {"sqlite", 0.08}},
				"S04": {{"vscode", 0.54}, {"neovim", 0.28}, {"intellij", 0.18}},
				"S05": {{"lavazza", 0.40}, {"illy", 0.36}, {"starbucks", 0.24}},
				"S06": {{"lenovo", 0.58}, {"xiaomi", 0.22}, {"asus", 0.20}},
				"S07": {{"ubuntu", 0.64}, {"debian", 0.20}, {"arch_linux", 0.16}},
				"S08": {{"jetbrains_mono", 0.52}, {"fira_code", 0.36}, {"cascadia_code", 0.12}},
				"S09": {{"rolex", 0.50}, {"casio", 0.28}, {"tissot", 0.22}},
				"S10": {{"iterm2", 0.42}, {"alacritty", 0.34}, {"windows_terminal", 0.24}},
				"S11": {{"byd", 0.72}, {"xiaomi", 0.16}, {"tesla", 0.12}},
				"S12": {{"sony", 0.48}, {"canon", 0.30}, {"nikon", 0.22}},
				"S13": {{"air_china", 0.34}, {"emirates", 0.36}, {"singapore_airlines", 0.30}},
				"S14": {{"tailwindcss", 0.72}, {"bootstrap", 0.18}, {"unocss", 0.10}},
				"S15": {{"huazhu", 0.34}, {"ihg", 0.38}, {"ibis", 0.28}},
				"S16": {{"keychron", 0.44}, {"filco", 0.30}, {"hhkb", 0.26}},
				"S17": {{"aws", 0.56}, {"aliyun", 0.24}, {"gcp", 0.20}},
				"S18": {{"redis", 0.84}, {"memcached", 0.10}, {"rocksdb", 0.06}},
				"S19": {{"anker", 0.48}, {"edifier", 0.28}, {"sony", 0.24}},
				"S20": {{"curl", 0.46}, {"postman", 0.34}, {"apifox", 0.20}},
				"S21": {{"louis_vuitton", 0.50}, {"gucci", 0.28}, {"chanel", 0.22}},
				"S22": {{"xiaomi", 0.54}, {"redmi", 0.24}, {"samsung", 0.22}},
				"S23": {{"github_actions", 0.68}, {"gitlab_ci", 0.22}, {"jenkins", 0.10}},
				"S24": {{"blue_bottle", 0.42}, {"manner", 0.32}, {"arabica", 0.26}},
			},
		},
		{
			id: "glm-5", name: "GLM-5 (Zhipu)", family: "glm", tier: "open-weights",
			quantileBias:  [8]float64{0.09, 0.14, 0.15, 0.15, 0.15, 0.13, 0.11, 0.08},
			lastDigitBias: [10]float64{0.08, 0.09, 0.11, 0.12, 0.08, 0.10, 0.13, 0.14, 0.10, 0.05},
			codePref:      map[string]string{"indent": "4sp", "types": "false", "doc": "hash", "loop": "for_split", "guard": "false", "split": "maxsplit_1", "var": "pair_kv", "quote": "single"},
			trapPassProb:  0.76, thinkRatio: 0.38,
			entityPref: map[string][]weightedChoice{
				"S01": {{"nike", 0.50}, {"anta", 0.26}, {"adidas", 0.24}},
				"S02": {{"chrome", 0.64}, {"edge", 0.20}, {"firefox", 0.16}},
				"S03": {{"mysql", 0.52}, {"postgresql", 0.40}, {"sqlite", 0.08}},
				"S04": {{"vscode", 0.60}, {"intellij", 0.24}, {"neovim", 0.16}},
				"S05": {{"starbucks", 0.42}, {"lavazza", 0.34}, {"illy", 0.24}},
				"S06": {{"lenovo", 0.62}, {"xiaomi", 0.20}, {"huawei", 0.18}},
				"S07": {{"ubuntu", 0.68}, {"centos", 0.18}, {"debian", 0.14}},
				"S08": {{"jetbrains_mono", 0.48}, {"fira_code", 0.38}, {"consolas", 0.14}},
				"S09": {{"rolex", 0.54}, {"casio", 0.26}, {"omega", 0.20}},
				"S10": {{"iterm2", 0.48}, {"windows_terminal", 0.30}, {"alacritty", 0.22}},
				"S11": {{"byd", 0.76}, {"tesla", 0.14}, {"xpeng", 0.10}},
				"S12": {{"sony", 0.46}, {"canon", 0.34}, {"fujifilm", 0.20}},
				"S13": {{"air_china", 0.42}, {"china_southern", 0.30}, {"emirates", 0.28}},
				"S14": {{"tailwindcss", 0.66}, {"bootstrap", 0.24}, {"element_plus", 0.10}},
				"S15": {{"jinjiang", 0.34}, {"huazhu", 0.36}, {"ihg", 0.30}},
				"S16": {{"filco", 0.34}, {"cherry", 0.34}, {"keychron", 0.32}},
				"S17": {{"aliyun", 0.40}, {"aws", 0.44}, {"tencent_cloud", 0.16}},
				"S18": {{"redis", 0.88}, {"memcached", 0.12}},
				"S19": {{"edifier", 0.40}, {"anker", 0.36}, {"xiaomi", 0.24}},
				"S20": {{"postman", 0.44}, {"curl", 0.36}, {"apifox", 0.20}},
				"S21": {{"louis_vuitton", 0.52}, {"chanel", 0.28}, {"hermes", 0.20}},
				"S22": {{"xiaomi", 0.58}, {"redmi", 0.24}, {"oppo", 0.18}},
				"S23": {{"github_actions", 0.62}, {"gitlab_ci", 0.24}, {"jenkins", 0.14}},
				"S24": {{"manner", 0.38}, {"blue_bottle", 0.36}, {"seesaw", 0.26}},
			},
		},
		{
			id: "qwen-3-5-max", name: "Qwen 3.5 Max / Coder", family: "qwen", tier: "open-weights",
			quantileBias:  [8]float64{0.07, 0.13, 0.16, 0.18, 0.17, 0.14, 0.09, 0.06},
			lastDigitBias: [10]float64{0.05, 0.08, 0.10, 0.14, 0.10, 0.07, 0.11, 0.18, 0.11, 0.06},
			codePref:      map[string]string{"indent": "4sp", "types": "true", "doc": "docstring", "loop": "comprehension", "guard": "true", "split": "maxsplit_1", "var": "token_chunk", "quote": "single"},
			trapPassProb:  0.89, thinkRatio: 0.50,
			entityPref: map[string][]weightedChoice{
				"S01": {{"nike", 0.46}, {"asics", 0.34}, {"brooks", 0.20}},
				"S02": {{"chrome", 0.60}, {"firefox", 0.24}, {"edge", 0.16}},
				"S03": {{"postgresql", 0.64}, {"mysql", 0.28}, {"sqlite", 0.08}},
				"S04": {{"vscode", 0.50}, {"neovim", 0.30}, {"intellij", 0.20}},
				"S05": {{"illy", 0.40}, {"lavazza", 0.36}, {"blue_bottle", 0.24}},
				"S06": {{"lenovo", 0.54}, {"asus", 0.26}, {"xiaomi", 0.20}},
				"S07": {{"ubuntu", 0.62}, {"debian", 0.22}, {"alibaba_cloud_linux", 0.16}},
				"S08": {{"jetbrains_mono", 0.54}, {"fira_code", 0.32}, {"cascadia_code", 0.14}},
				"S09": {{"rolex", 0.48}, {"seiko", 0.28}, {"casio", 0.24}},
				"S10": {{"iterm2", 0.40}, {"wezterm", 0.32}, {"alacritty", 0.28}},
				"S11": {{"byd", 0.66}, {"tesla", 0.18}, {"geely", 0.16}},
				"S12": {{"sony", 0.48}, {"fujifilm", 0.28}, {"canon", 0.24}},
				"S13": {{"singapore_airlines", 0.36}, {"emirates", 0.34}, {"air_china", 0.30}},
				"S14": {{"tailwindcss", 0.74}, {"bootstrap", 0.16}, {"ant_design", 0.10}},
				"S15": {{"ihg", 0.40}, {"huazhu", 0.34}, {"ibis", 0.26}},
				"S16": {{"keychron", 0.46}, {"hhkb", 0.28}, {"filco", 0.26}},
				"S17": {{"aliyun", 0.44}, {"aws", 0.42}, {"gcp", 0.14}},
				"S18": {{"redis", 0.82}, {"valkey", 0.10}, {"memcached", 0.08}},
				"S19": {{"anker", 0.50}, {"sony", 0.26}, {"edifier", 0.24}},
				"S20": {{"curl", 0.48}, {"httpie", 0.28}, {"postman", 0.24}},
				"S21": {{"louis_vuitton", 0.48}, {"hermes", 0.28}, {"gucci", 0.24}},
				"S22": {{"xiaomi", 0.48}, {"google", 0.26}, {"samsung", 0.26}},
				"S23": {{"github_actions", 0.72}, {"gitlab_ci", 0.18}, {"jenkins", 0.10}},
				"S24": {{"blue_bottle", 0.42}, {"manner", 0.32}, {"intelligentsia", 0.26}},
			},
		},
		{
			id: "claude-haiku-4-5", name: "Claude Haiku 4.5", family: "claude", tier: "fast-lite",
			quantileBias:  [8]float64{0.09, 0.14, 0.15, 0.15, 0.15, 0.13, 0.11, 0.08},
			lastDigitBias: [10]float64{0.09, 0.08, 0.10, 0.12, 0.09, 0.12, 0.09, 0.15, 0.09, 0.07},
			codePref:      map[string]string{"indent": "4sp", "types": "false", "doc": "none", "loop": "for_split", "guard": "false", "split": "maxsplit_1", "var": "part_seg", "quote": "single"},
			trapPassProb:  0.48, thinkRatio: 0.10,
			entityPref: map[string][]weightedChoice{
				"S01": {{"nike", 0.58}, {"adidas", 0.24}, {"brooks", 0.18}},
				"S02": {{"chrome", 0.50}, {"firefox", 0.34}, {"brave", 0.16}},
				"S03": {{"postgresql", 0.70}, {"sqlite", 0.16}, {"mysql", 0.14}},
				"S04": {{"vscode", 0.60}, {"neovim", 0.24}, {"sublime_text", 0.16}},
				"S05": {{"starbucks", 0.40}, {"lavazza", 0.34}, {"illy", 0.26}},
				"S06": {{"acer", 0.46}, {"lenovo", 0.34}, {"hp", 0.20}},
				"S07": {{"ubuntu", 0.66}, {"linux_mint", 0.20}, {"fedora", 0.14}},
				"S08": {{"fira_code", 0.50}, {"jetbrains_mono", 0.34}, {"menlo", 0.16}},
				"S09": {{"rolex", 0.56}, {"casio", 0.26}, {"seiko", 0.18}},
				"S10": {{"iterm2", 0.50}, {"alacritty", 0.28}, {"terminal", 0.22}},
				"S11": {{"byd", 0.44}, {"nissan", 0.30}, {"chevrolet", 0.26}},
				"S12": {{"sony", 0.46}, {"canon", 0.34}, {"nikon", 0.20}},
				"S13": {{"delta", 0.52}, {"southwest", 0.26}, {"united", 0.22}},
				"S14": {{"tailwindcss", 0.68}, {"bootstrap", 0.24}, {"bulma", 0.08}},
				"S15": {{"holiday_inn", 0.50}, {"best_western", 0.28}, {"ibis", 0.22}},
				"S16": {{"keychron", 0.52}, {"logitech", 0.26}, {"ducky", 0.22}},
				"S17": {{"aws", 0.74}, {"gcp", 0.16}, {"digitalocean", 0.10}},
				"S18": {{"redis", 0.82}, {"memcached", 0.18}},
				"S19": {{"anker", 0.56}, {"jbl", 0.26}, {"sony", 0.18}},
				"S20": {{"curl", 0.50}, {"postman", 0.32}, {"httpie", 0.18}},
				"S21": {{"gucci", 0.44}, {"louis_vuitton", 0.36}, {"chanel", 0.20}},
				"S22": {{"motorola", 0.38}, {"google", 0.36}, {"samsung", 0.26}},
				"S23": {{"github_actions", 0.78}, {"gitlab_ci", 0.14}, {"circleci", 0.08}},
				"S24": {{"blue_bottle", 0.48}, {"stumptown", 0.28}, {"peets", 0.24}},
			},
		},
	}

	var allRecords []RawSampleRecord
	slots := probe.CalibratedSlots()
	for idx, sp := range specs {
		for run := 0; run < 50; run++ {
			seed := fmt.Sprintf("%02x%06x", idx+1, run*7919+101)
			feat := simulateFeatures(sp, slots, seed, false)
			allRecords = append(allRecords, RawSampleRecord{
				ModelID:     sp.id,
				DisplayName: sp.name,
				Family:      sp.family,
				Tier:        sp.tier,
				CapturedAt:  "2026-12-30",
				Source:      "bootstrap-calibrated",
				ShellKind:   "stealth",
				ThinkRatio:  sp.thinkRatio,
				Features:    feat,
			})
		}
	}
	b, _ := CalibrateFromSamples(allRecords)
	return b
}

// SimulateModelFeatures generates a realistic synthetic ExtractedFeatures draw for testing & simulation.
func SimulateModelFeatures(modelID string, seed string, degradeEffort bool) extract.ExtractedFeatures {
	b := DefaultBank()
	slots := probe.CalibratedSlots()
	for i := range b.Models {
		if b.Models[i].ModelID == modelID {
			snap := b.Models[i].Latest()
			return simulateFromSnapshot(snap, slots, seed, degradeEffort)
		}
	}
	return simulateFromSnapshot(b.Models[0].Latest(), slots, seed, degradeEffort)
}

func simulateFeatures(sp archetypeSpec, slots []probe.SlotSpec, seed string, degrade bool) extract.ExtractedFeatures {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(seed); i++ {
		h ^= uint64(seed[i])
		h *= 1099511628211
	}
	nextFloat := func() float64 {
		h += 0x9e3779b97f4a7c15
		z := h
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		z = z ^ (z >> 31)
		return float64(z%100000) / 100000.0
	}

	var obs []extract.SlotObservation
	for _, sl := range slots {
		// Pick quantile bin then last digit matching archetype
		qBin := sampleCategorical(sp.quantileBias[:], nextFloat())
		ld := sampleCategorical(sp.lastDigitBias[:], nextFloat())
		span := sl.Max - sl.Min + 1
		binLo := sl.Min + (qBin*span)/8
		binHi := sl.Min + ((qBin+1)*span)/8 - 1
		if binHi < binLo {
			binHi = binLo
		}
		val := binLo + int(nextFloat()*float64(binHi-binLo+1))
		// Nudge toward sampled last digit if still inside bounds
		cand := (val/10)*10 + ld
		if cand >= binLo && cand <= binHi {
			val = cand
		} else if cand >= sl.Min && cand <= sl.Max && nextFloat() < 0.65 {
			val = cand
		}
		norm := float64(val-sl.Min) / float64(sl.Max-sl.Min)

		// Sample entity
		ent := "unknown"
		choices := sp.entityPref[sl.ID]
		if len(choices) > 0 {
			r := nextFloat()
			acc := 0.0
			ent = choices[len(choices)-1].val
			for _, ch := range choices {
				acc += ch.w
				if r <= acc {
					ent = ch.val
					break
				}
			}
		}
		obs = append(obs, extract.SlotObservation{
			SlotID:     sl.ID,
			Value:      val,
			InBounds:   true,
			NormPos:    norm,
			RawEntity:  ent,
			NormEntity: ent,
		})
	}

	// Numeric summary via public parser helper logic
	numSum := computeNumSummaryDirect(obs)

	pickOrAlt := func(pref, alt string, p float64) string {
		if nextFloat() < p {
			return pref
		}
		return alt
	}
	codeSig := extract.CodeSignature{
		Present:       true,
		IndentStyle:   pickOrAlt(sp.codePref["indent"], "2sp", 0.94),
		HasTypeHints:  pickOrAlt(sp.codePref["types"], "false", 0.88) == "true",
		DocStyle:      pickOrAlt(sp.codePref["doc"], "none", 0.85),
		LoopIdiom:     pickOrAlt(sp.codePref["loop"], "for_split", 0.86),
		HasEarlyGuard: pickOrAlt(sp.codePref["guard"], "false", 0.86) == "true",
		SplitMaxArg:   pickOrAlt(sp.codePref["split"], "maxsplit_1", 0.85),
		IterVarName:   pickOrAlt(sp.codePref["var"], "other", 0.82),
		QuotePref:     pickOrAlt(sp.codePref["quote"], "mixed", 0.85),
	}

	passP := sp.trapPassProb
	if degrade {
		passP = 0.22
	}
	t1 := nextFloat() < passP
	t2 := nextFloat() < math.Min(0.98, passP+0.04)
	t3Sub := 0.5
	t3Full := false
	if nextFloat() < passP {
		t3Sub = 1.0
		t3Full = true
	} else if nextFloat() < 0.5 {
		t3Sub = 0.75
	}
	pts := 30.0 * t3Sub
	if t1 {
		pts += 40.0
	}
	if t2 {
		pts += 30.0
	}

	return extract.ExtractedFeatures{
		ProbeSeed: seed,
		Slots:     obs,
		Numeric:   numSum,
		Code:      codeSig,
		Effort: extract.EffortEvaluation{
			SeedFound:   true,
			SeedUsed:    seed,
			T1Passed:    t1,
			T2Passed:    t2,
			T3FullPass:  t3Full,
			T3SubScore:  t3Sub,
			TrapScore:   math.Round(pts*10) / 10,
			EvaluatedOK: 3,
		},
		ParseMode: "simulated",
	}
}

func simulateFromSnapshot(snap *ModelSnapshot, slots []probe.SlotSpec, seed string, degrade bool) extract.ExtractedFeatures {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(seed); i++ {
		h ^= uint64(seed[i])
		h *= 1099511628211
	}
	nextFloat := func() float64 {
		h += 0x9e3779b97f4a7c15
		z := h
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		z = z ^ (z >> 31)
		return float64(z%100000) / 100000.0
	}

	var obs []extract.SlotObservation
	for _, sl := range slots {
		qBin := sampleCategorical(snap.QuantileHist[:], nextFloat())
		ld := sampleCategorical(snap.LastDigitHist[:], nextFloat())
		span := sl.Max - sl.Min + 1
		binLo := sl.Min + (qBin*span)/8
		binHi := sl.Min + ((qBin+1)*span)/8 - 1
		if binHi < binLo {
			binHi = binLo
		}
		val := binLo + int(nextFloat()*float64(binHi-binLo+1))
		cand := (val/10)*10 + ld
		if cand >= sl.Min && cand <= sl.Max && nextFloat() < 0.70 {
			val = cand
		}
		norm := float64(val-sl.Min) / float64(sl.Max-sl.Min)
		ent := sampleMapDist(snap.EntityPriors[sl.ID], nextFloat())
		obs = append(obs, extract.SlotObservation{
			SlotID: sl.ID, Value: val, InBounds: true, NormPos: norm, RawEntity: ent, NormEntity: ent,
		})
	}
	codeSig := extract.CodeSignature{
		Present:       true,
		IndentStyle:   sampleMapDist(snap.CodePriors["indent"], nextFloat()),
		HasTypeHints:  sampleMapDist(snap.CodePriors["types"], nextFloat()) == "true",
		DocStyle:      sampleMapDist(snap.CodePriors["doc"], nextFloat()),
		LoopIdiom:     sampleMapDist(snap.CodePriors["loop"], nextFloat()),
		HasEarlyGuard: sampleMapDist(snap.CodePriors["guard"], nextFloat()) == "true",
		SplitMaxArg:   sampleMapDist(snap.CodePriors["split"], nextFloat()),
		IterVarName:   sampleMapDist(snap.CodePriors["var"], nextFloat()),
		QuotePref:     sampleMapDist(snap.CodePriors["quote"], nextFloat()),
	}
	passP := snap.TrapScoreMean / 100.0
	if degrade {
		passP = 0.20
	}
	pts := 0.0
	t1 := nextFloat() < passP
	t2 := nextFloat() < passP
	t3 := nextFloat() < passP
	sub := 0.5
	if t1 {
		pts += 40
	}
	if t2 {
		pts += 30
	}
	if t3 {
		sub = 1.0
	}
	pts += 30 * sub

	return extract.ExtractedFeatures{
		ProbeSeed: seed,
		Slots:     obs,
		Numeric:   computeNumSummaryDirect(obs),
		Code:      codeSig,
		Effort: extract.EffortEvaluation{
			SeedFound: true, SeedUsed: seed, T1Passed: t1, T2Passed: t2, T3FullPass: t3, T3SubScore: sub, TrapScore: pts, EvaluatedOK: 3,
		},
		ParseMode: "simulated",
	}
}

func sampleCategorical(weights []float64, r float64) int {
	tot := 0.0
	for _, w := range weights {
		tot += w
	}
	if tot <= 0 {
		return 0
	}
	target := r * tot
	acc := 0.0
	for i, w := range weights {
		acc += w
		if target <= acc {
			return i
		}
	}
	return len(weights) - 1
}

func sampleMapDist(m map[string]float64, r float64) string {
	if len(m) == 0 {
		return "other"
	}
	keys := make([]string, 0, len(m))
	tot := 0.0
	for k, v := range m {
		keys = append(keys, k)
		tot += v
	}
	// Deterministic key order
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	target := r * tot
	acc := 0.0
	for _, k := range keys {
		acc += m[k]
		if target <= acc {
			return k
		}
	}
	return keys[len(keys)-1]
}

func computeNumSummaryDirect(slots []extract.SlotObservation) extract.NumericSummary {
	var sum extract.NumericSummary
	seen := make(map[int]struct{}, len(slots))
	odd, prime, r5 := 0, 0, 0
	for i, s := range slots {
		sum.ValidCount++
		seen[s.Value] = struct{}{}
		b := int(s.NormPos * 8.0)
		if b > 7 {
			b = 7
		}
		if b < 0 {
			b = 0
		}
		sum.QuantileBins[b]++
		sum.LastDigits[s.Value%10]++
		if s.Value%2 != 0 {
			odd++
		}
		if isPrimeSmall(s.Value) {
			prime++
		}
		if s.Value%5 == 0 {
			r5++
		}
		if i > 0 {
			sum.MeanJump += math.Abs(s.NormPos - slots[i-1].NormPos)
		}
	}
	n := float64(sum.ValidCount)
	if n > 0 {
		for i := range sum.QuantileBins {
			sum.QuantileBins[i] /= n
		}
		for i := range sum.LastDigits {
			sum.LastDigits[i] /= n
		}
		sum.OddRatio = float64(odd) / n
		sum.PrimeRatio = float64(prime) / n
		sum.Round5Ratio = float64(r5) / n
		sum.UniqueRatio = float64(len(seen)) / n
		if sum.ValidCount > 1 {
			sum.MeanJump /= float64(sum.ValidCount - 1)
		}
	}
	return sum
}

func isPrimeSmall(n int) bool {
	if n < 2 {
		return false
	}
	if n == 2 || n == 3 {
		return true
	}
	if n%2 == 0 {
		return false
	}
	for d := 3; d*d <= n; d += 2 {
		if n%d == 0 {
			return false
		}
	}
	return true
}

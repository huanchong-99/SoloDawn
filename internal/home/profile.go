package home

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func profilePresent(p proto.ProfileSet) bool {
	return p != (proto.ProfileSet{})
}

func profileValidate(p proto.ProfileSet) *Refusal {
	if !boundedMemberText(p.Model, 100) || !boundedMemberText(p.Effort, 32) {
		return &Refusal{"bad_request", "model and effort allow up to 100 and 32 code points, respectively, without control characters"}
	}
	if !profileTierValid(p.Tier) {
		return &Refusal{"bad_request", "tier must be light, standard or strong"}
	}
	if p.Skills != nil && !profileSkills(*p.Skills) {
		return &Refusal{"bad_request", "skills must be one line of up to 200 code points"}
	}
	return nil
}

func boundedMemberText(text *string, limit int) bool {
	return text == nil || (utf8.RuneCountInString(*text) <= limit && strings.IndexFunc(*text, unicode.IsControl) == -1)
}

func profileSkills(text string) bool {
	return utf8.RuneCountInString(text) <= 200 && !strings.ContainsAny(text, "\r\n")
}

func profileTierValid(tier *string) bool {
	return tier == nil || profileTier(*tier) != 0
}

func profileTier(tier string) int {
	switch tier {
	case "light":
		return 1
	case "standard":
		return 2
	case "strong":
		return 3
	default:
		return 0
	}
}

func profileUpdate(profile proto.Profile, p proto.ProfileSet) proto.Profile {
	if profile.Tier == "" {
		profile.Tier = "standard"
	}
	grpSetOpt(&profile.Model, p.Model)
	grpSetOpt(&profile.Effort, p.Effort)
	grpSetOpt(&profile.Tier, p.Tier)
	grpSetOpt(&profile.Skills, p.Skills)
	return profile
}

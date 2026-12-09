package model

const (
	// DefaultCoverPosY 个人主页封面垂直居中默认位置（CSS background-position 50%）。
	DefaultCoverPosY = 50

	// 表单输入长度与安全边界常量
	UsernameMinRunes      = 2
	UsernameMaxRunes      = 16
	PasswordMinLen        = 6
	ThreadTitleMinRunes   = 4
	ThreadTitleMaxRunes   = 60
	ThreadContentMinRunes = 5
	ReplyContentMinRunes  = 2
	MaxThreadTags         = 4
	MaxTagRunes           = 16
	MinPollOptions        = 2
	MaxPollOptions        = 6
	MaxMentionsPerPost    = 5
	MaxReportDetailRunes  = 300
	MaxSysMsgTitleRunes   = 160
	MaxSysMsgContentRunes = 500
	MaxAdminCoinDelta     = 10000

	// 分页硬保护上限
	MaxListPageSize  = 50
	MaxReplyPageSize = 100

	// 页面固定栅格切片条数
	HomeOverviewBoardsLimit = 6
	HomeHotThreadsLimit     = 5
	HomeHotTagsLimit        = 12
	HomeActiveUsersLimit    = 4
	RelatedThreadsLimit     = 6
	LeaderboardDefaultLimit = 30
	ProfileHeatmapWeeks     = 26

	// 打赏默认与单次上限
	DefaultReplyTipCoins = 5
	MaxReplyTipCoins     = 50

	// 帖内付费解锁隐藏内容酷币边界
	MinHiddenUnlockCoins     = 1
	MaxHiddenUnlockCoins     = 200
	DefaultHiddenUnlockCoins = 10

	// 版块发帖准入策略枚举与边界
	BoardPostPermAll       = "all"
	BoardPostPermStaffOnly = "staff_only"
	BoardPostPermClosed    = "closed"
	MinBoardPostLevel      = 1
	MaxBoardPostLevel      = 8
	MaxBoardPostDays       = 365
)

// AllowedBountyTiers 悬赏问答允许选择的托管酷币档位。
var AllowedBountyTiers = []uint{0, 20, 50, 100}

// IsValidBountyTier 判断给定悬赏金额是否在系统允许的档位中。
func IsValidBountyTier(coins uint) bool {
	for _, tier := range AllowedBountyTiers {
		if coins == tier {
			return true
		}
	}
	return false
}

// AllowedThreadTipTiers 主题打赏允许选择的酷币档位。
var AllowedThreadTipTiers = []int{5, 10, 20}

// IsValidThreadTipTier 判断给定主题打赏金额是否在允许档位中。
func IsValidThreadTipTier(amount int) bool {
	for _, tier := range AllowedThreadTipTiers {
		if amount == tier {
			return true
		}
	}
	return false
}

package slash

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/ritsec/ops-bot-iii/commands/slash/permission"
	"github.com/ritsec/ops-bot-iii/data"
	"github.com/ritsec/ops-bot-iii/helpers"
	"github.com/ritsec/ops-bot-iii/logging"
	"github.com/sirupsen/logrus"
	"gopkg.in/DataDog/dd-trace-go.v1/ddtrace/tracer"
)

// SigninHistory lists when signins of a type occurred within the last N hours/days/weeks
func SigninHistory() (*discordgo.ApplicationCommand, func(s *discordgo.Session, i *discordgo.InteractionCreate)) {
	minValue := float64(0)
	maxValueHours := float64(24 * 31) // ~1 month, expressed in hours
	maxValueDays := float64(366)
	maxValueWeeks := float64(52)
	return &discordgo.ApplicationCommand{
			Name:                     "signinhistory",
			Description:              "List when signins of a type occurred within the last N hours/days/weeks",
			DefaultMemberPermissions: &permission.IGLead,
			Options: []*discordgo.ApplicationCommandOption{
				{
					Name:        "type",
					Description: "The type of signin",
					Type:        discordgo.ApplicationCommandOptionString,
					Required:    true,
					Choices:     append([]*discordgo.ApplicationCommandOptionChoice{{Name: "All", Value: "All"}}, helpers.SigninTypeChoices()...),
				},
				{
					Name:        "hours",
					Description: "The number of hours to query for",
					Type:        discordgo.ApplicationCommandOptionInteger,
					Required:    false,
					MinValue:    &minValue,
					MaxValue:    maxValueHours,
				},
				{
					Name:        "days",
					Description: "The number of days to query for",
					Type:        discordgo.ApplicationCommandOptionInteger,
					Required:    false,
					MinValue:    &minValue,
					MaxValue:    maxValueDays,
				},
				{
					Name:        "weeks",
					Description: "The number of weeks to query for",
					Type:        discordgo.ApplicationCommandOptionInteger,
					Required:    false,
					MinValue:    &minValue,
					MaxValue:    maxValueWeeks,
				},
			},
		},
		func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			span := tracer.StartSpan(
				"commands.slash.signinhistory:SigninHistory",
				tracer.ResourceName("/signinhistory"),
			)
			defer span.Finish()

			signinType := i.ApplicationCommandData().Options[0].StringValue()

			var (
				hours int
				days  int
				weeks int
			)

			if len(i.ApplicationCommandData().Options) > 1 {
				for _, option := range i.ApplicationCommandData().Options[1:] {
					switch option.Name {
					case "hours":
						hours = int(option.IntValue())
					case "days":
						days = int(option.IntValue())
					case "weeks":
						weeks = int(option.IntValue())
					}
				}
			}

			// Inform user that no time window was set and exit
			if hours == 0 && days == 0 && weeks == 0 {
				err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Flags:   discordgo.MessageFlagsEphemeral,
						Content: "At least one of hours, days, or weeks must be set to a value greater than 0.",
					},
				})
				if err != nil {
					logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				}
				return
			}

			// Bound the combined window before any work happens: it must not exceed
			// 400 days. The per-unit MaxValue caps above are generous on purpose; this
			// enforces the total using overflow-safe integer arithmetic.
			const maxWindowDays = 400
			if hours > maxWindowDays*24 || days > maxWindowDays || weeks > maxWindowDays/7 || hours+days*24+weeks*168 > maxWindowDays*24 {
				err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Flags:   discordgo.MessageFlagsEphemeral,
						Content: "The requested window exceeds 400 days — please narrow it down.",
					},
				})
				if err != nil {
					logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				}
				return
			}

			entSigninType := helpers.StringToType(signinType)

			since := time.Now().Add(-(time.Duration(hours)*time.Hour + time.Duration(days)*24*time.Hour + time.Duration(weeks)*7*24*time.Hour))

			// Initial message
			err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Flags:   discordgo.MessageFlagsEphemeral,
					Content: "OBIII is processing...",
				},
			})
			if err != nil {
				logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				return
			}

			signins, total, err := data.Signin.ListByTypeSince(
				since,
				entSigninType,
				span.Context(),
			)
			if err != nil {
				logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				errorMessage := "Something went wrong querying signins — please try again later."
				if _, editErr := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &errorMessage}); editErr != nil {
					logging.Error(s, editErr.Error(), i.Member.User, span, logrus.Fields{"error": editErr})
				}
				return
			}

			const maxEntries = 30

			message := ""
			if len(signins) == 0 {
				message = fmt.Sprintf("No signins of type `%s` found in the last hours=%d,days=%d,weeks=%d", signinType, hours, days, weeks)
			} else {
				message += fmt.Sprintf("Signin Type: `%s`\nTime Delta: `hours=%d,days=%d,weeks=%d`\n\n", signinType, hours, days, weeks)
				for x, signin := range signins {
					if x >= maxEntries {
						break
					}

					// Wait for 1 seconds after every 8 user's username is called
					if x > 0 && x%8 == 0 {
						time.Sleep(1 * time.Second)
					}

					user, err := s.User(signin.Edges.User.ID)
					if err != nil {
						logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
						return
					}

					message += fmt.Sprintf("%s - %s\n", signin.Timestamp.UTC().Format("2006-01-02 15:04 UTC"), user.Username)
				}
				if total > maxEntries {
					message += fmt.Sprintf("(truncated: showing first %d of %d total signins)", maxEntries, total)
				}
			}

			if len(message) > 2000 {
				message = message[:2000]
				message = message[:strings.LastIndex(message, "\n")]
			}

			// Followup message
			_, err = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
				Content: &message,
			})
			if err != nil {
				logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				return
			}
		}
}

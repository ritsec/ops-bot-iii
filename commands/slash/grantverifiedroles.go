package slash

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/ritsec/ops-bot-iii/commands/slash/permission"
	"github.com/ritsec/ops-bot-iii/data"
	"github.com/ritsec/ops-bot-iii/logging"
	"github.com/sirupsen/logrus"
	"gopkg.in/DataDog/dd-trace-go.v1/ddtrace/tracer"
)

// GrantVerifiedRoles is an admin command that grants the member-verified role to
// every user who has a verified email in the database
func GrantVerifiedRoles() (*discordgo.ApplicationCommand, func(s *discordgo.Session, i *discordgo.InteractionCreate)) {
	return &discordgo.ApplicationCommand{
			Name:                     "grantverifiedroles",
			Description:              "Grant the member-verified role to all users who have a verified email in the database",
			DefaultMemberPermissions: &permission.Admin,
		},
		func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			span := tracer.StartSpan(
				"commands.slash.grantverifiedroles:GrantVerifiedRoles",
				tracer.ResourceName("/grantverifiedroles"),
			)
			defer span.Finish()

			logging.Debug(s, "GrantVerifiedRoles command received", i.Member.User, span)

			eligible, err := data.User.ListVerifiedEmailUsers(span.Context())
			if err != nil {
				logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				err = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Flags:   discordgo.MessageFlagsEphemeral,
						Content: "Something went wrong while looking up eligible users. Please try again.",
					},
				})
				if err != nil {
					logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				}
				return
			}

			// Nothing to do if there are no eligible users
			if len(eligible) == 0 {
				err = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Flags:   discordgo.MessageFlagsEphemeral,
						Content: "No users with a verified email in the database were found. Nothing to do.",
					},
				})
				if err != nil {
					logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				}
				return
			}

			// The member-verified role must be configured before it can be granted
			if memberVerifiedRole == "" {
				err = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Flags:   discordgo.MessageFlagsEphemeral,
						Content: "The member-verified role is not configured (commands.member.member_verified_role_id).",
					},
				})
				if err != nil {
					logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				}
				return
			}

			// Initial message
			err = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Flags:   discordgo.MessageFlagsEphemeral,
					Content: "OBIII is granting the member-verified role to all eligible users...",
				},
			})
			if err != nil {
				logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				return
			}

			// Processing: grant the role to each eligible user, continuing past
			// individual failures (e.g., users no longer in the guild) so a full
			// summary is always reported
			granted, failed := 0, 0
			for x, userID := range eligible {
				// Wait for 1 second after every 8 role additions to stay under rate limits
				if x > 0 && x%8 == 0 {
					time.Sleep(1 * time.Second)
				}

				if err := s.GuildMemberRoleAdd(i.GuildID, userID, memberVerifiedRole); err != nil {
					failed++
					logging.Debug(s, fmt.Sprintf("Failed to grant member-verified role to %s: %v", userID, err), i.Member.User, span)
					continue
				}
				granted++
			}

			// Followup message
			followUpMessage := fmt.Sprintf("Granted the member-verified role to %d of %d eligible user(s).", granted, len(eligible))
			if failed > 0 {
				followUpMessage += fmt.Sprintf(" %d could not be granted (e.g., no longer in the guild).", failed)
			}
			_, err = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
				Content: &followUpMessage,
			})
			if err != nil {
				logging.Error(s, err.Error(), i.Member.User, span, logrus.Fields{"error": err})
				return
			}
		}
}

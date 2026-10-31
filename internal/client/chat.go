package client

// Patch #6: typed chat (the same patch as the "patch nº 5" of the monorepo launcher; here #5 is the region name).
// Without it the client only sends emotes.
//
// The client's ChatComponent (SendChatMessage, 0x143e83920) drops, before it goes on the wire, every message of a
// locked channel while the SocialComponent has text communication marked NotAllowed (2): Area, Global, Guild, Group,
// Raid, Faction, Recruitment, Help, Trading, GroupFinder, GameModeMatch; a whisper goes through its own lock. Only the
// Emote passes. The locks are born as 2 (0x143ed5bc0) and only go back to 0 in 0x143ef4f80 when the AGS privacy check
// does not apply; when it applies, the client asks the (stubbed) privacy service for the player's settings, which is
// a gRPC service fixed at 127.0.0.1:5999 (the same fixed host as the FCS stub). On the player's machine nobody
// answers there: Game.log fills with "SocialComponent: Retrying request to get player's privacy settings" and the
// lock stays at 2 for the whole session.
//
// The whole check (the request, the service client at 0x143edff00 and the handler 0x143f01320) depends on the
// configuration javelin.social.enable-vpc-restrictions, registered with default true at 0x14616d992 (`mov r8b, 1`
// before the registration of the vtable+0x60). The exe is AZ_RETAIL_CONFIG: it does not read cfg files, and the
// setting is not a console cvar. The patch changes the default to false: 0x143ef4f80 then takes the branch that
// zeroes the locks (Allowed) and no privacy request is sent. The span checked starts at the `lea rdx` of the
// setting's name (its displacement points to the string at ChatPatchNameRVA), so a different exe is never written.

const (
	// ChatPatchRVA is the `lea rdx, [rip+0x216976a]` ("javelin.social.enable-vpc-restrictions").
	ChatPatchRVA uint64 = 0x616d97f
	// ChatPatchImmOffset is the byte of the `mov r8b, 1` immediate (RVA 0x616d994) inside the span.
	ChatPatchImmOffset = 0x616d994 - 0x616d97f
	// ChatPatchNameRVA is the setting's name string in .rdata.
	ChatPatchNameRVA uint64 = 0x82d70f0
	// ChatPatchName is the text that must be at ChatPatchNameRVA.
	ChatPatchName = "javelin.social.enable-vpc-restrictions"
)

// ChatPatch: `lea rdx,[name] | lea rcx,[rbp+0x95d8] | call 0x12ef6d0 | mov r8b,1 | lea rdx,[rbp+0x95d8]`, and only
// the immediate of the mov changes (1 -> 0).
var ChatPatch = func() CodePatch {
	orig := []byte{
		0x48, 0x8D, 0x15, 0x6A, 0x97, 0x16, 0x02, // lea rdx, [rip+0x216976a] -> ChatPatchNameRVA
		0x48, 0x8D, 0x8D, 0xD8, 0x95, 0x00, 0x00, // lea rcx, [rbp+0x95d8]
		0xE8, 0x3E, 0x1D, 0x18, 0xFB, // call 0x12ef6d0 (builds the name)
		0x41, 0xB0, 0x01, // mov r8b, 1 (the default)
		0x48, 0x8D, 0x95, 0xD8, 0x95, 0x00, 0x00, // lea rdx, [rbp+0x95d8]
	}
	patched := append([]byte(nil), orig...)
	patched[ChatPatchImmOffset] = 0x00
	return CodePatch{RVA: ChatPatchRVA, Orig: orig, New: patched}
}()

# Authorisation

```
https://id.twitch.tv/oauth2/authorize
?response_type=code
&client_id=3xxw98sg01cxuxwtolq7o3mlg9uh7o
&redirect_uri=http://localhost
&scope=chat:read+chat:edit+channel:bot+chat:moderate+moderator:read:followers
```

`moderator:read:followers` is needed for the latest-follower overlay
(`/overlay/follower`). The bot account must also be a moderator of the channel,
otherwise the followers lookup is skipped (stats/uptime/viewers still work
without it). After changing scopes, delete `oAuthConf.json` and restart so a new
authorization code is exchanged.
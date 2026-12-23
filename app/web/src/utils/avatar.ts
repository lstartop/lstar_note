/**
 * Gitee's `/user` endpoint answers with `https://gitee.com/assets/no_portrait.png`
 * when the account has no picture. Rendering that URL shows a gray silhouette
 * that looks exactly like the logged-out placeholder, so account rows treat it
 * as "no avatar" and fall back to the provider mark (the same thing the toolbar
 * avatar button does).
 */
const PLACEHOLDER_AVATARS = [/\/assets\/no_portrait\.png/i]

/** Returns a usable avatar URL, or '' when the provider sent a placeholder. */
export function accountAvatar(acc: { avatar?: string }): string {
  const url = (acc.avatar || '').trim()
  if (!url) return ''
  return PLACEHOLDER_AVATARS.some((re) => re.test(url)) ? '' : url
}

/**
 * The admin's line on a ticket whose review reaches no one (BAT-167): the
 * ticket's flags name the roles its review waits on that no member able to
 * submit it holds, and only an admin can give one. Its words end at the
 * link to Team; more counts the roles the flags leave out. Undefined for
 * anyone else, and with no roles.
 */
export function reviewUnheldHint(roles: readonly string[] | null | undefined, admin: boolean, more = 0): string | undefined {
  if (!admin || !roles?.length) return undefined
  const names = more > 0 ? `${roles.join(', ')} or ${more} more` : roles.length === 1 ? roles[0] : `${roles.slice(0, -1).join(', ')} or ${roles[roles.length - 1]}`
  return `Nobody who can review holds the ${names} role, so this review reaches no one. Give ${roles.length + more === 1 ? 'it' : 'one of them'} to a person, or to an agent whose connection holds write:`
}

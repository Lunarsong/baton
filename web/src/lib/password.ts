// The password rules of plan section 4, checked before sending: 12 to 256
// characters, no composition rules, never the handle. The server checks
// them again.

export interface PasswordErrors {
  password?: string
  again?: string
}

export function checkNewPassword(password: string, again: string, handle?: string): PasswordErrors {
  const out: PasswordErrors = {}
  const n = [...password].length
  if (n < 12) out.password = 'At least 12 characters.'
  else if (n > 256) out.password = 'At most 256 characters.'
  else if (handle && password.toLowerCase() === handle.toLowerCase()) out.password = 'It must not be the handle.'
  if (!out.password && again !== password) out.again = 'The two passwords differ.'
  return out
}

/** A handle as the API takes it: lower-case letters, digits, ".", "_" and "-", at most 40. */
export function checkHandle(handle: string): string {
  if (handle === '') return 'Required.'
  if (!/^[a-z0-9][a-z0-9._-]{0,39}$/.test(handle)) return 'Lower-case letters, digits, ".", "_" and "-", starting with a letter or digit; at most 40.'
  return ''
}

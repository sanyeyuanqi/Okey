/** Frozen amounts keep their native units until payment registration. */
export function formatPayables(usd = 0, cny = 0, digits = 5): string {
  const dollars = '$' + usd.toFixed(digits)
  if (!cny) return dollars
  const yuan = '¥' + cny.toFixed(digits)
  return usd ? dollars + ' + ' + yuan : yuan
}

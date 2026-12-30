// PROTOTYPE: what the black bar sets. Outside the components, so that it survives a change of variant.
const asked = new URLSearchParams(location.search).get('variant')?.toUpperCase() ?? '0'
export const view = $state({
  variant: ['0', 'A', 'B', 'C'].includes(asked) ? asked : '0',
  preset: '',
  dark: matchMedia('(prefers-color-scheme: dark)').matches,
})

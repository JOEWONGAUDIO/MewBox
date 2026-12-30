// Each deployment keeps separate browser preferences, even on the same origin.
const value = import.meta.env.VITE_TARGET
export const target = value === 'fnos' || value === 'synology' ? value : 'docker'

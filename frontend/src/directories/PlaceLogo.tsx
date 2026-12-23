import type { directory } from '../api'

// The logos of the places of the catalog come with the app (scripts/icons): showing them
// reaches no other computer. They belong to their owners and only name the places.
const files = import.meta.glob<string>('./icons/*.png', { eager: true, query: '?url', import: 'default' })
const icons = new Map(Object.entries(files).map(([path, url]) => [path.slice('./icons/'.length, -'.png'.length), url]))

export function PlaceLogo({ place }: { place: Pick<directory.Directory, 'id' | 'name'> }) {
  const url = icons.get(place.id)
  const box = 'size-9 shrink-0 rounded-md border border-line'
  if (url) return <img src={url} alt="" loading="lazy" decoding="async" className={`${box} bg-white object-contain p-0.5`} />
  return (
    <span aria-hidden className={`${box} flex items-center justify-center bg-plane text-sm font-semibold text-soft uppercase`}>
      {[...place.name.trim()][0] ?? '?'}
    </span>
  )
}

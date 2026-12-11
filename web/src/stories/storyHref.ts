import { createContext, useContext } from 'react'

/**
 * Where a link to a story goes. The app links to /stories/:id; the
 * read-only share view provides its own addresses.
 */
export const StoryHrefContext = createContext((id: number) => `/stories/${id}`)

export const useStoryHref = () => useContext(StoryHrefContext)

import { del, getJSON, patchJSON, postJSON, putJSON, putText, uploadFile, type AuthState } from './client'
import type {
  Account,
  AccountLink,
  ResetResult,
  LinkInfo,
  Member,
  NewUserInput,
  ServiceToken,
  TreeRole,
  UserPatch,
  UserSummary,
  ApiToken,
  ApiTokenInput,
  EventInput,
  Family,
  FamilyInput,
  LifeEvent,
  ParsedDate,
  Person,
  PersonDetail,
  PersonInput,
  PersonList,
  Place,
  PlaceInput,
  RelativeInput,
  RelativeResult,
  Repository,
  Source,
  SourceDetail,
  SourceInput,
  TreeGraph,
  Media,
  MediaRef,
  Transcript,
  RegionInput,
  ImportReport,
  VerifyReport,
  CheckReport,
  DateChange,
  DateProposals,
  MissingReport,
  RelationshipReport,
  DayReport,
  ShareInfo,
  ShareLink,
  ShareLinkInput,
  CalendarFeed,
  LogEntry,
  LogEntryInput,
  ResearchTask,
  ResearchTaskInput,
  SuggestionReport,
  ApplyResult,
  MatchCandidate,
  RecordTemplate,
  Transcription,
  TranscriptionInput,
  TranscriptionRow,
  Heirloom,
  HeirloomInput,
  HeirloomRef,
  MapData,
  Story,
  StoryInput,
  StoryRef,
  Stats,
  ImmichSettings,
  ImmichTestResult,
  ImmichLink,
  PersonImmich,
  ImmichCandidates,
  ImmichPhotoPage,
  ImmichAddResult,
} from './types'

const qs = (params: Record<string, string | number>) =>
  new URLSearchParams(Object.entries(params).map(([k, v]) => [k, String(v)])).toString()

export const listPersons = (q: string, limit: number, offset: number, signal?: AbortSignal) =>
  getJSON<PersonList>(`/persons?${qs({ q, limit, offset })}`, signal)
export const getPerson = (id: number, signal?: AbortSignal) => getJSON<PersonDetail>(`/persons/${id}`, signal)
export const createPerson = (input: PersonInput) => postJSON<Person>('/persons', input)
export const updatePerson = (id: number, input: PersonInput) => putJSON<Person>(`/persons/${id}`, input)
export const deletePerson = (id: number) => del(`/persons/${id}`)
export const addRelative = (id: number, input: RelativeInput) =>
  postJSON<RelativeResult>(`/persons/${id}/relatives`, input)

export const createEvent = (input: EventInput) => postJSON<LifeEvent>('/events', input)
export const updateEvent = (id: number, input: EventInput) => putJSON<LifeEvent>(`/events/${id}`, input)
export const deleteEvent = (id: number) => del(`/events/${id}`)

export const updateFamily = (id: number, input: FamilyInput) => putJSON<Family>(`/families/${id}`, input)
export const deleteFamily = (id: number) => del(`/families/${id}`)
export const removeChild = (familyId: number, childId: number) => del(`/families/${familyId}/children/${childId}`)

export const listPlaces = (q: string, signal?: AbortSignal) => getJSON<Place[]>(`/places?${qs({ q, limit: 20 })}`, signal)
export const createPlace = (input: PlaceInput) => postJSON<Place>('/places', input)

export const parseDate = (q: string, signal?: AbortSignal) => getJSON<ParsedDate>(`/dates/parse?${qs({ q })}`, signal)

export const getTree = (id: number, opts: { up: number; down: number; siblings: boolean }, signal?: AbortSignal) =>
  getJSON<TreeGraph>(`/tree/${id}?${qs({ up: opts.up, down: opts.down, siblings: opts.siblings ? 1 : 0 })}`, signal)

export const listSources = (q: string, signal?: AbortSignal) => getJSON<Source[]>(`/sources?${qs({ q, limit: 100 })}`, signal)
export const getSource = (id: number, signal?: AbortSignal) => getJSON<SourceDetail>(`/sources/${id}`, signal)
export const createSource = (input: SourceInput) => postJSON<Source>('/sources', input)
export const updateSource = (id: number, input: SourceInput) => putJSON<Source>(`/sources/${id}`, input)
export const deleteSource = (id: number) => del(`/sources/${id}`)

export const listRepositories = (q: string, signal?: AbortSignal) =>
  getJSON<Repository[]>(`/repositories?${qs({ q })}`, signal)
export const createRepository = (name: string) =>
  postJSON<Repository>('/repositories', { name, address: '', url: '', notes: '' })

export type MediaOwner = { entityType: 'person' | 'event' | 'family' | 'source' | 'heirloom' | 'story'; entityId: number }

export const listMedia = (owner: MediaOwner | null, signal?: AbortSignal) =>
  getJSON<MediaRef[]>(`/media${owner ? `?${qs(owner)}` : '?limit=200'}`, signal)
export const uploadMedia = (file: File, owner: MediaOwner | null, voiceOf?: number) => {
  const params = qs({ ...(owner ?? {}), ...(voiceOf ? { voiceOf } : {}) })
  return uploadFile<Media>(`/media${params ? `?${params}` : ''}`, file)
}
export const getMedia = (id: number, signal?: AbortSignal) => getJSON<Media>(`/media/${id}`, signal)
export const updateMedia = (id: number, input: { title: string; date: string; description: string; transcript: string }) =>
  putJSON<Media>(`/media/${id}`, input)
export const deleteMedia = (id: number) => del(`/media/${id}`)
export const linkMedia = (id: number, owner: MediaOwner) => postJSON<Media>(`/media/${id}/links`, owner)
export const unlinkMedia = (id: number, owner: MediaOwner) => del(`/media/${id}/links/${owner.entityType}/${owner.entityId}`)
export const addRegion = (id: number, input: RegionInput) => postJSON<Media>(`/media/${id}/regions`, input)
export const updateRegion = (regionId: number, input: RegionInput) => putJSON<Media>(`/media/regions/${regionId}`, input)
export const deleteRegion = (regionId: number) => del(`/media/regions/${regionId}`)
export const setPortrait = (personId: number, mediaId: number | null, regionId: number | null) =>
  putJSON<unknown>(`/persons/${personId}/portrait`, { mediaId, regionId })

export const mediaFileUrl = (id: number) => `/api/media/${id}/file`
export const captionsUrl = (id: number) => `/api/media/${id}/transcript.vtt`

export const listVoices = (personId: number, signal?: AbortSignal) =>
  getJSON<MediaRef[]>(`/media?${qs({ voiceOf: personId })}`, signal)
export const addVoice = (mediaId: number, personId: number) => postJSON<Media>(`/media/${mediaId}/voices`, { personId })
export const removeVoice = (mediaId: number, personId: number) => del(`/media/${mediaId}/voices/${personId}`)
export const getTranscript = (mediaId: number, signal?: AbortSignal) =>
  getJSON<Transcript>(`/media/${mediaId}/transcript`, signal)
/** Sends WebVTT, SRT or Whisper JSON as it is; the server recognises the format. */
export const importTranscript = (mediaId: number, text: string) =>
  putText<Transcript>(`/media/${mediaId}/transcript`, text)
export const deleteTranscript = (mediaId: number) => del(`/media/${mediaId}/transcript`)
export const setSpeaker = (mediaId: number, speaker: string, personId: number | null) =>
  putJSON<Transcript>(`/media/${mediaId}/speakers`, { speaker, personId })
export const thumbUrl = (id: number, size: 128 | 256 | 512 | 1024, regionId?: number | null) =>
  `/api/media/${id}/thumb?size=${size}${regionId ? `&region=${regionId}` : ''}`

export const importGedcom = (file: File, mode: 'empty' | 'replace') =>
  uploadFile<ImportReport>(`/import/gedcom?${qs({ mode })}`, file)
export const importGramps = (file: File, media: File | null, mode: 'empty' | 'replace') =>
  uploadFile<ImportReport>(`/import/gramps?${qs({ mode })}`, file, media ? { media } : {})

export type ExportVersion = '5.5.1' | '7.0'
export type Privacy = 'all' | 'exclude-living' | 'name-only'
export const exportUrl = (version: ExportVersion, privacy: Privacy, format: 'ged' | 'gedzip') =>
  `/api/export/gedcom?${qs({ version, privacy, format })}`
export const verifyExport = (version: ExportVersion) => getJSON<VerifyReport>(`/export/verify?${qs({ version })}`)

export const getChecks = (personId: number | null, signal?: AbortSignal) =>
  getJSON<CheckReport>(`/checks${personId ? `?${qs({ person: personId })}` : ''}`, signal)
export const getMissing = (signal?: AbortSignal) => getJSON<MissingReport>('/missing', signal)
export const getDateProposals = (signal?: AbortSignal) => getJSON<DateProposals>('/dates/proposals', signal)
export const normalizeDates = (changes: DateChange[]) =>
  postJSON<{ updated: number; skipped: number }>('/dates/normalize', { changes })
export const getRelationship = (a: number, b: number, signal?: AbortSignal) =>
  getJSON<RelationshipReport>(`/relationship?${qs({ a, b })}`, signal)

export const listShareLinks = (signal?: AbortSignal) => getJSON<ShareLink[]>('/share-links', signal)
export const createShareLink = (input: ShareLinkInput) => postJSON<ShareLink>('/share-links', input)
export const revokeShareLink = (id: number) => del(`/share-links/${id}`)
export const getOnThisDay = (month: number, day: number, signal?: AbortSignal) =>
  getJSON<DayReport>(`/onthisday?${qs({ month, day })}`, signal)

/** The read-only API of a share link; the token stands in for a session. */
export const shareApi = (token: string) => {
  const base = `/share/${encodeURIComponent(token)}`
  return {
    info: (signal?: AbortSignal) => getJSON<ShareInfo>(base, signal),
    persons: (q: string, signal?: AbortSignal) => getJSON<PersonList>(`${base}/persons?${qs({ q })}`, signal),
    person: (id: number, signal?: AbortSignal) => getJSON<PersonDetail>(`${base}/persons/${id}`, signal),
    tree: (id: number, opts: { up: number; down: number }, signal?: AbortSignal) =>
      getJSON<TreeGraph>(`${base}/tree/${id}?${qs(opts)}`, signal),
    onThisDay: (month: number, day: number, signal?: AbortSignal) =>
      getJSON<DayReport>(`${base}/onthisday?${qs({ month, day })}`, signal),
    personStories: (id: number, signal?: AbortSignal) => getJSON<StoryRef[]>(`${base}/persons/${id}/stories`, signal),
    story: (id: number, signal?: AbortSignal) => getJSON<Story>(`${base}/stories/${id}`, signal),
    portraitUrl: (personId: number, size: 128 | 256) => `/api${base}/persons/${personId}/portrait?size=${size}`,
  }
}

export const listCalendarFeeds = (signal?: AbortSignal) => getJSON<CalendarFeed[]>('/calendar-feeds', signal)
export const createCalendarFeed = (input: { label: string; includeLiving: boolean }) =>
  postJSON<CalendarFeed>('/calendar-feeds', input)
export const revokeCalendarFeed = (id: number) => del(`/calendar-feeds/${id}`)

export const listApiTokens = (signal?: AbortSignal) => getJSON<ApiToken[]>('/tokens', signal)
export const createApiToken = (input: ApiTokenInput & { currentPassword: string }) =>
  postJSON<ApiToken>('/tokens', input)
export const revokeApiToken = (id: number) => del(`/tokens/${id}`)

export type ResearchQuery = { status?: string; person?: number; task?: number; limit?: number }
const researchQs = (f: ResearchQuery) =>
  qs(Object.fromEntries(Object.entries(f).filter(([, v]) => v !== undefined && v !== '')) as Record<string, string | number>)

export const listTasks = (f: ResearchQuery, signal?: AbortSignal) => getJSON<ResearchTask[]>(`/research/tasks?${researchQs(f)}`, signal)
export const createTask = (input: ResearchTaskInput) => postJSON<ResearchTask>('/research/tasks', input)
export const updateTask = (id: number, input: ResearchTaskInput) => putJSON<ResearchTask>(`/research/tasks/${id}`, input)
export const deleteTask = (id: number) => del(`/research/tasks/${id}`)
export const listLog = (f: ResearchQuery, signal?: AbortSignal) => getJSON<LogEntry[]>(`/research/log?${researchQs(f)}`, signal)
export const createLogEntry = (input: LogEntryInput) => postJSON<LogEntry>('/research/log', input)
export const updateLogEntry = (id: number, input: LogEntryInput) => putJSON<LogEntry>(`/research/log/${id}`, input)
export const deleteLogEntry = (id: number) => del(`/research/log/${id}`)
export const getSuggestions = (personId: number, signal?: AbortSignal) =>
  getJSON<SuggestionReport>(`/research/suggestions?${qs({ person: personId })}`, signal)

export const listTemplates = (signal?: AbortSignal) => getJSON<RecordTemplate[]>('/templates', signal)
export const createTemplate = (t: RecordTemplate) => postJSON<RecordTemplate>('/templates', t)
export const updateTemplate = (id: number, t: RecordTemplate) => putJSON<RecordTemplate>(`/templates/${id}`, t)
export const deleteTemplate = (id: number) => del(`/templates/${id}`)
export const listTranscriptions = (signal?: AbortSignal) => getJSON<Transcription[]>('/transcriptions', signal)
export const getTranscription = (id: number, signal?: AbortSignal) => getJSON<Transcription>(`/transcriptions/${id}`, signal)
export const createTranscription = (input: TranscriptionInput) => postJSON<Transcription>('/transcriptions', input)
export const updateTranscription = (id: number, input: TranscriptionInput) => putJSON<Transcription>(`/transcriptions/${id}`, input)
export const deleteTranscription = (id: number) => del(`/transcriptions/${id}`)
export const applyTranscription = (id: number) => postJSON<ApplyResult>(`/transcriptions/${id}/apply`, {})
export const matchRows = (date: string, rows: TranscriptionRow[]) =>
  postJSON<MatchCandidate[][]>('/transcriptions/match', { date, rows })

export const listHeirlooms = (f: { q?: string; person?: number }, signal?: AbortSignal) =>
  getJSON<HeirloomRef[]>(`/heirlooms?${qs({ q: f.q ?? '', person: f.person ?? 0 })}`, signal)
export const getHeirloom = (id: number, signal?: AbortSignal) => getJSON<Heirloom>(`/heirlooms/${id}`, signal)
export const createHeirloom = (input: HeirloomInput) => postJSON<Heirloom>('/heirlooms', input)
export const updateHeirloom = (id: number, input: HeirloomInput) => putJSON<Heirloom>(`/heirlooms/${id}`, input)
export const deleteHeirloom = (id: number) => del(`/heirlooms/${id}`)

export interface StoryFilter {
  q?: string
  person?: number
  kind?: string
  mood?: string
  year?: number
}
export const listStories = (f: StoryFilter, signal?: AbortSignal) =>
  getJSON<StoryRef[]>(
    `/stories?${qs({ q: f.q ?? '', person: f.person ?? 0, kind: f.kind ?? '', mood: f.mood ?? '', year: f.year ?? 0 })}`,
    signal,
  )
export const getStory = (id: number, signal?: AbortSignal) => getJSON<Story>(`/stories/${id}`, signal)
export const createStory = (input: StoryInput) => postJSON<Story>('/stories', input)
export const updateStory = (id: number, input: StoryInput) => putJSON<Story>(`/stories/${id}`, input)
export const deleteStory = (id: number) => del(`/stories/${id}`)

export const getStats = (signal?: AbortSignal) => getJSON<Stats>('/stats', signal)
export const getMapData = (scope: 'all' | 'ancestors' | 'descendants', root: number | null, signal?: AbortSignal) =>
  getJSON<MapData>(`/map?${qs({ scope, root: root ?? 0 })}`, signal)

export const getImmichSettings = (signal?: AbortSignal) => getJSON<ImmichSettings>('/immich/settings', signal)
export const saveImmichSettings = (input: { url: string; apiKey: string }) =>
  putJSON<ImmichSettings>('/immich/settings', input)
export const deleteImmichSettings = () => del('/immich/settings')
export const testImmich = () => postJSON<ImmichTestResult>('/immich/test')
export const getPersonImmich = (personId: number, signal?: AbortSignal) =>
  getJSON<PersonImmich>(`/persons/${personId}/immich`, signal)
export const listImmichCandidates = (personId: number, q: string, limit: number, signal?: AbortSignal) =>
  getJSON<ImmichCandidates>(`/persons/${personId}/immich/candidates?${qs({ q, limit })}`, signal)
export const linkImmich = (personId: number, immichPersonId: string) =>
  putJSON<ImmichLink>(`/persons/${personId}/immich`, { immichPersonId })
export const unlinkImmich = (personId: number) => del(`/persons/${personId}/immich`)
export const listImmichPhotos = (personId: number, page: number, size: number, signal?: AbortSignal) =>
  getJSON<ImmichPhotoPage>(`/persons/${personId}/immich/assets?${qs({ page, size })}`, signal)
/** Adds photos to the person: linked by default, kept as a copy in GoTree with copy. */
export const addImmichPhotos = (personId: number, assetIds: string[], copy: boolean) =>
  postJSON<{ results: ImmichAddResult[] }>(`/persons/${personId}/immich/add`, { assetIds, copy })
export const copyLinkedMedia = (mediaId: number) =>
  postJSON<{ media: Media; preview: boolean }>(`/immich/media/${mediaId}/copy`)
export const immichPortrait = (personId: number, assetId: string) =>
  postJSON<Person>(`/persons/${personId}/immich/portrait`, { assetId })
export const immichFaceUrl = (immichPersonId: string) => `/api/immich/people/${immichPersonId}/thumbnail`
export const immichPreviewUrl = (assetId: string) => `/api/immich/assets/${assetId}/preview`

export const listUsers = (signal?: AbortSignal) => getJSON<UserSummary[]>('/users', signal)
export const createUser = (input: NewUserInput) =>
  postJSON<{ user: UserSummary; link?: AccountLink }>('/users', input)
export const updateUser = (id: number, patch: UserPatch) => patchJSON<UserSummary>(`/users/${id}`, patch)
export const deleteUser = (id: number) => del(`/users/${id}`)
export const resetUserPassword = (id: number, input: { password: string } | { link: true }) =>
  postJSON<ResetResult>(`/users/${id}/password`, input)
export const listServiceTokens = (id: number, signal?: AbortSignal) =>
  getJSON<ServiceToken[]>(`/users/${id}/tokens`, signal)
export const createServiceToken = (id: number, input: ApiTokenInput & { treeId: number; currentPassword: string }) =>
  postJSON<ServiceToken>(`/users/${id}/tokens`, input)
export const revokeServiceToken = (id: number, tokenId: number) => del(`/users/${id}/tokens/${tokenId}`)

export const getAccount = (signal?: AbortSignal) => getJSON<Account>('/account', signal)
export const updateAccount = (displayName: string) => patchJSON<Account>('/account', { displayName })
export const changePassword = (currentPassword: string, newPassword: string) =>
  postJSON<void>('/account/password', { currentPassword, newPassword })
export const signOutOtherSessions = () => postJSON<{ signedOut: number }>('/account/sign-out-others')
export const revokeOwnTokens = () => postJSON<{ revoked: number }>('/account/revoke-tokens')

export const getAccountLink = (token: string, signal?: AbortSignal) =>
  getJSON<LinkInfo>(`/auth/links/${encodeURIComponent(token)}`, signal)
export const redeemAccountLink = (token: string, password: string) =>
  postJSON<AuthState>(`/auth/links/${encodeURIComponent(token)}`, { password })

export const listMembers = (treeId: number, signal?: AbortSignal) =>
  getJSON<Member[]>(`/trees/${treeId}/members`, signal)
export const addMember = (treeId: number, username: string, role: TreeRole) =>
  postJSON<Member>(`/trees/${treeId}/members`, { username, role })
export const setMemberRole = (treeId: number, userId: number, role: TreeRole) =>
  patchJSON<Member>(`/trees/${treeId}/members/${userId}`, { role })
export const removeMember = (treeId: number, userId: number) => del(`/trees/${treeId}/members/${userId}`)

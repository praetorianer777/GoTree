import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import { createStory, updateStory } from '../api/endpoints'
import type { PersonRef, PlaceRef, Story, StoryKind, StoryLink, StoryMood, StoryPrivacy } from '../api/types'
import { Choice } from '../components/Choice'
import { Dialog } from '../components/Dialog'
import { SelectField, TextAreaField } from '../components/Field'
import { Form } from '../components/Form'
import { TextField } from '../components/TextField'
import { PersonPicker } from '../people/PersonPicker'
import { PlaceField } from '../people/PlaceField'
import { CitationEditor, type PendingCitation } from '../sources/CitationEditor'
import { StoryLinksField } from './StoryLinksField'
import { storyKinds, storyMoods } from './storyText'

interface Props {
  story?: Story
  /** A first person a new story is about, e.g. from their page. */
  about?: PersonRef
  onClose: () => void
  onSaved?: (s: Story) => void
}

export function StoryDialog({ story, about, onClose, onSaved }: Props) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [title, setTitle] = useState(story?.title ?? '')
  const [text, setText] = useState(story?.text ?? '')
  const [date, setDate] = useState(story?.date ?? '')
  const [place, setPlace] = useState<PlaceRef | null>(story?.place ?? null)
  const [kind, setKind] = useState<StoryKind>(story?.kind ?? 'memory')
  const [mood, setMood] = useState<StoryMood>(story?.mood ?? '')
  const [author, setAuthor] = useState<PersonRef | null>(story?.author ?? null)
  const [privacy, setPrivacy] = useState<StoryPrivacy>(story?.privacy ?? 'family')
  const [links, setLinks] = useState<StoryLink[]>(
    story?.links ?? (about ? [{ entityType: 'person', entityId: about.id, persons: [about] }] : []),
  )
  const [addCitations, setAddCitations] = useState<PendingCitation[]>([])
  const [removeCitations, setRemoveCitations] = useState<number[]>([])
  const save = useMutation({
    mutationFn: () => {
      const input = {
        title,
        text,
        date,
        placeId: place?.id ?? null,
        kind,
        mood,
        authorId: author?.id ?? null,
        privacy,
        links: links.map(({ entityType, entityId }) => ({ entityType, entityId })),
        addCitations: addCitations.map(({ sourceId, page, quality, text }) => ({ sourceId, page, quality, text })),
        removeCitations,
      }
      return story ? updateStory(story.id, input) : createStory(input)
    },
    onSuccess: (s) => {
      void queryClient.invalidateQueries({ queryKey: ['stories'] })
      void queryClient.invalidateQueries({ queryKey: ['dashboard'] })
      onSaved?.(s)
      onClose()
    },
  })
  const fields = save.error instanceof ApiError ? save.error.fields : {}

  return (
    <Dialog open onClose={onClose} title={story ? t('story.edit') : t('story.new')} wide>
      <Form
        onSubmit={() => save.mutate()}
        onCancel={onClose}
        submitLabel={t('common.save')}
        busy={save.isPending}
        error={
          save.error && Object.keys(fields).length === 0
            ? t('common.saveFailed', { message: save.error.message })
            : null
        }
      >
        <TextField
          label={t('story.title')}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          error={fields.title}
        />
        <TextAreaField
          label={t('story.text')}
          hint={t('story.textHint')}
          rows={12}
          value={text}
          onChange={(e) => setText(e.target.value)}
          error={fields.text}
        />
        <div className="grid gap-4 sm:grid-cols-3">
          <TextField
            label={t('story.date')}
            hint={t('date.hint')}
            value={date}
            onChange={(e) => setDate(e.target.value)}
            error={fields.date}
          />
          <SelectField
            label={t('story.kind')}
            value={kind}
            onChange={(e) => setKind(e.target.value as StoryKind)}
            error={fields.kind}
          >
            {storyKinds.map((k) => (
              <option key={k} value={k}>
                {t(`story.kinds.${k}`)}
              </option>
            ))}
          </SelectField>
          <SelectField
            label={t('story.mood')}
            value={mood}
            onChange={(e) => setMood(e.target.value as StoryMood)}
            error={fields.mood}
          >
            {storyMoods.map((m) => (
              <option key={m} value={m}>
                {m ? t(`story.moods.${m}`) : t('story.moodUnset')}
              </option>
            ))}
          </SelectField>
        </div>
        <PlaceField value={place} onChange={setPlace} error={fields.placeId} />
        <PersonPicker label={t('story.author')} value={author} onChange={setAuthor} error={fields.authorId} />
        <StoryLinksField value={links} onChange={setLinks} error={fields.links} />
        <Choice
          legend={t('story.privacyLegend')}
          value={privacy}
          onChange={setPrivacy}
          options={(['family', 'private'] as const).map((p) => ({
            value: p,
            label: t(`story.privacy.${p}`),
            hint: t(`story.privacyHint.${p}`),
          }))}
        />
        <CitationEditor
          existing={story?.citations ?? []}
          removed={removeCitations}
          onRemovedChange={setRemoveCitations}
          added={addCitations}
          onAddedChange={setAddCitations}
          error={fields['citations.sourceId'] ?? fields.removeCitations}
        />
      </Form>
    </Dialog>
  )
}

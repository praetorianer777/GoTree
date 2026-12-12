import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { getPerson } from '../api/endpoints'
import type { LifeEvent, PersonDetail, PersonRef, StoryLink } from '../api/types'
import { Button } from '../components/Button'
import { SelectField } from '../components/Field'
import { otherPartner } from '../people/familyLabel'
import { PersonPicker } from '../people/PersonPicker'
import { linkLabel } from './storyText'

interface Props {
  value: StoryLink[]
  onChange: (links: StoryLink[]) => void
  error?: string
}

const key = (l: Pick<StoryLink, 'entityType' | 'entityId'>) => `${l.entityType}:${l.entityId}`

/** The people, families and events a story is about. */
export function StoryLinksField({ value, onChange, error }: Props) {
  const { t } = useTranslation()
  const [person, setPerson] = useState<PersonRef | null>(null)
  const [choice, setChoice] = useState('')
  const detail = useQuery({
    queryKey: ['person', person?.id],
    queryFn: ({ signal }) => getPerson(person?.id ?? 0, signal),
    enabled: person !== null,
  })
  const options = detail.data ? linkOptions(detail.data).filter((o) => !value.some((l) => key(l) === key(o))) : []
  const selected = options.find((o) => key(o) === choice) ?? options[0]

  return (
    <fieldset className="space-y-3">
      <legend className="font-semibold">{t('story.about')}</legend>
      {error && (
        <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
          {error}
        </p>
      )}
      {value.length === 0 ? (
        <p className="text-sm text-slate-600 dark:text-slate-400">{t('story.noLinks')}</p>
      ) : (
        <ul className="space-y-1">
          {value.map((l) => (
            <li key={key(l)} className="flex flex-wrap items-center justify-between gap-2">
              <span>{linkLabel(t, l)}</span>
              <Button type="button" variant="ghost" onClick={() => onChange(value.filter((x) => key(x) !== key(l)))}>
                {t('story.removeLink', { name: linkLabel(t, l) })}
              </Button>
            </li>
          ))}
        </ul>
      )}
      <div className="space-y-3 rounded-lg border border-slate-200 p-3 dark:border-slate-800">
        <PersonPicker
          label={t('story.addLinkPerson')}
          value={person}
          onChange={(p) => {
            setPerson(p)
            setChoice('')
          }}
        />
        {person && detail.isPending && <p role="status">{t('app.loading')}</p>}
        {person && detail.data && options.length === 0 && (
          <p className="text-sm text-slate-600 dark:text-slate-400">{t('story.allLinked')}</p>
        )}
        {selected && (
          <div className="flex flex-wrap items-end gap-2">
            <div className="min-w-0 flex-1">
              <SelectField
                label={t('story.linkWhat')}
                value={key(selected)}
                onChange={(e) => setChoice(e.target.value)}
              >
                {options.map((o) => (
                  <option key={key(o)} value={key(o)}>
                    {linkLabel(t, o)}
                  </option>
                ))}
              </SelectField>
            </div>
            <Button
              type="button"
              variant="secondary"
              onClick={() => {
                onChange([...value, selected])
                setChoice('')
              }}
            >
              + {t('story.addLink')}
            </Button>
          </div>
        )}
      </div>
    </fieldset>
  )
}

function asRef(p: PersonDetail): PersonRef {
  return {
    id: p.id,
    givenNames: p.givenNames,
    surname: p.surname,
    sex: p.sex,
    birthDate: '',
    deathDate: '',
    living: p.living,
    portrait: null,
  }
}

function eventLink(e: LifeEvent, persons: PersonRef[]): StoryLink {
  return {
    entityType: 'event',
    entityId: e.id,
    persons,
    eventType: e.customLabel ? `${e.type}:${e.customLabel}` : e.type,
    eventDate: e.date.raw,
  }
}

/** What a story can be linked to through one person. */
function linkOptions(p: PersonDetail): StoryLink[] {
  const me = asRef(p)
  const out: StoryLink[] = [{ entityType: 'person', entityId: p.id, persons: [me] }]
  for (const e of p.events) {
    if (e.personId === p.id) out.push(eventLink(e, [me]))
  }
  for (const f of p.partnerFamilies) {
    const other = otherPartner(f, p.id)
    const partners = other ? [me, other] : [me]
    out.push({ entityType: 'family', entityId: f.id, persons: partners })
    for (const e of f.events) out.push(eventLink(e, partners))
  }
  return out
}

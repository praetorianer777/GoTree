import {
  GenerationLabel,
  LineageEdge,
  LineageFrame,
  LineagePerson,
  LineageRepeat,
  LineageRings,
  LineageUnknown,
} from './lineageNodes'
import { JunctionNode, PersonNode, RepeatNode, UnknownNode } from './nodes'
import { VineEdge } from './VineEdge'

export const nodeTypes = {
  person: PersonNode,
  junction: JunctionNode,
  unknown: UnknownNode,
  repeat: RepeatNode,
  'lineage-person': LineagePerson,
  'lineage-junction': LineageRings,
  'lineage-unknown': LineageUnknown,
  'lineage-repeat': LineageRepeat,
  'lineage-generation': GenerationLabel,
  'lineage-frame': LineageFrame,
}
export const edgeTypes = { vine: VineEdge, lineage: LineageEdge }

/**
 * How the chart looks: vines between parchment cards, plain connector
 * lines, or a printed generational lineage with gold connectors.
 */
export type TreeLook = 'leafy' | 'plain' | 'lineage'

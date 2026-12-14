import {
  GenerationLabel,
  LineageEdge,
  LineageFrame,
  LineagePerson,
  LineageRepeat,
  LineageRings,
  LineageUnknown,
} from './lineageNodes'
import { JunctionNode, PersonNode, RepeatNode, RouteEdge, UnknownNode } from './nodes'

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
export const edgeTypes = { lineage: LineageEdge, route: RouteEdge }


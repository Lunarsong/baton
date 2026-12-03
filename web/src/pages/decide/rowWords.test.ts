// Decide's row in words (R466, R469, R472; d16b A): what a decision is
// about, the ticket's title and its project or effort; who asked whom;
// and the tickets that wait on it.
import { describe, expect, it } from 'vitest'
import { aboutOf, askedLine, waitsOn, type ListArc, type ListTicket } from './rowWords'

const tickets = new Map<string, ListTicket>([
  ['PA-6', { key: 'PA-6', title: 'Apply the discount code before the gift card', arc: 'PA-1' }],
  ['PA-14', { key: 'PA-14', title: 'Refund a part of an order to the card', arc: 'PA-13' }],
  ['PA-1', { key: 'PA-1', title: 'Gift cards', arc: 'PA-1' }],
  ['PA-13', { key: 'PA-13', title: 'Gift card refunds', arc: 'PA-13' }],
  ['PA-12', { key: 'PA-12', title: 'Fix the footer link' }],
  ['PA-9', { key: 'PA-9', title: 'A title the server cut at eighty characters', truncated: true, arc: 'PA-8' }],
])
const arcs = new Map<string, ListArc>([
  ['PA-1', { key: 'PA-1', title: 'Gift cards', steps: 7, steps_done: 1 }],
  ['PA-13', { key: 'PA-13', title: 'Gift card refunds', parent: 'PA-1', steps: 5, steps_done: 1 }],
  ['PA-8', { key: 'PA-8', title: 'Receipts and their', truncated: true, steps: 8, steps_done: 0 }],
])

describe('aboutOf (the row\'s about line, R469, R472)', () => {
  it('names the ticket, then "in the <name> project" or "in the <name> effort"', () => {
    expect(aboutOf('PA-6', tickets, arcs)).toEqual({ title: 'Apply the discount code before the gift card', where: 'in the Gift cards project' })
    expect(aboutOf('PA-14', tickets, arcs)).toEqual({ title: 'Refund a part of an order to the card', where: 'in the Gift card refunds effort' })
  })
  it('names a project or an effort the decision is about once, with what it is', () => {
    expect(aboutOf('PA-1', tickets, arcs)).toEqual({ title: 'Gift cards', where: 'a project' })
    expect(aboutOf('PA-13', tickets, arcs)).toEqual({ title: 'Gift card refunds', where: 'an effort' })
  })
  it('marks a title the server cut', () => {
    expect(aboutOf('PA-9', tickets, arcs)).toEqual({ title: 'A title the server cut at eighty characters…', where: 'in the Receipts and their… project' })
  })
  it('names only the ticket when it is in no project, and nothing with no ticket or none listed', () => {
    expect(aboutOf('PA-12', tickets, arcs)).toEqual({ title: 'Fix the footer link' })
    expect(aboutOf(undefined, tickets, arcs)).toBeUndefined()
    expect(aboutOf('PA-99', tickets, arcs)).toBeUndefined()
    expect(aboutOf('PA-6', tickets, new Map())).toEqual({ title: 'Apply the discount code before the gift card' })
  })
})

describe('askedLine (who asked whom: "impl-1 asked you")', () => {
  const lead = { handle: 'lead', roles: ['owner'] }
  it('says you when it asks the viewer or a role they hold, else whom, as the card does', () => {
    expect(askedLine({ raised_by: 'impl-1', addressee: 'lead' }, lead)).toEqual({ who: 'impl-1', whom: 'you' })
    expect(askedLine({ raised_by: 'impl-1', addressee: 'role:owner' }, lead)).toEqual({ who: 'impl-1', whom: 'you, as owner' })
    expect(askedLine({ raised_by: 'impl-1', addressee: 'rev-1' }, lead)).toEqual({ who: 'impl-1', whom: 'rev-1' })
    expect(askedLine({ raised_by: 'impl-1', addressee: 'lead', addressees: ['lead', 'rev-1'] }, lead)).toEqual({ who: 'impl-1', whom: 'you and rev-1' })
    expect(askedLine({ raised_by: 'impl-1', addressee: 'lead', addressees: ['lead', 'rev-1'], addressees_omitted: 2 }, lead)).toEqual({ who: 'impl-1', whom: 'you and rev-1, and 2 more' })
  })
  it('says You on a decision the viewer raised, and yourself when it asks them too', () => {
    expect(askedLine({ raised_by: 'lead', addressee: 'impl-2' }, lead)).toEqual({ who: 'You', whom: 'impl-2' })
    expect(askedLine({ raised_by: 'lead', addressee: 'role:owner' }, lead)).toEqual({ who: 'You', whom: 'yourself, as owner' })
  })
  it('names no one when it asks no one yet', () => {
    expect(askedLine({ raised_by: 'impl-1' }, lead)).toEqual({ who: 'impl-1', whom: '' })
  })
})

describe('waitsOn (the tickets that wait on a decision)', () => {
  it('lists the tickets it blocks, and how many more the row leaves out', () => {
    expect(waitsOn({ blocks: ['PA-7'] })).toEqual({ keys: ['PA-7'], more: 0 })
    expect(waitsOn({ blocks: ['PA-2', 'PA-3'], blocks_count: 4 })).toEqual({ keys: ['PA-2', 'PA-3'], more: 2 })
    expect(waitsOn({ blocks: [], blocks_count: 3 })).toEqual({ keys: [], more: 3 })
  })
  it('is nothing when it blocks nothing', () => {
    expect(waitsOn({})).toBeUndefined()
    expect(waitsOn({ blocks: null, blocks_count: 0 })).toBeUndefined()
  })
})

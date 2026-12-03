import { describe, expect, it } from 'vitest'
import { wsFromPath, wsOfTicket } from './current'

describe('wsFromPath', () => {
  it('reads the workspace of a workspace page', () => {
    expect(wsFromPath('/w/PA/board')).toBe('PA')
    expect(wsFromPath('/w/BASIC/admin/config')).toBe('BASIC')
  })
  it('reads the workspace of a ticket page from its key', () => {
    expect(wsFromPath('/t/PA-7')).toBe('PA')
    expect(wsFromPath('/t/BASIC-12')).toBe('BASIC')
  })
  it('reads the workspace of a decision or a proposal page from its key (audit F06)', () => {
    expect(wsFromPath('/d/PA-D16')).toBe('PA')
    expect(wsFromPath('/p/BASIC-P2')).toBe('BASIC')
    expect(wsFromPath('/d/PA-16')).toBeUndefined()
    expect(wsFromPath('/p/pa-P1')).toBeUndefined()
    expect(wsFromPath('/decide')).toBeUndefined()
  })
  it('names none for other pages and malformed keys', () => {
    expect(wsFromPath('/')).toBeUndefined()
    expect(wsFromPath('/me/tokens')).toBeUndefined()
    expect(wsFromPath('/w/pa/board')).toBeUndefined()
    expect(wsOfTicket('7')).toBeUndefined()
  })
})

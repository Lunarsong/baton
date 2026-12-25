import { rereadTeam } from '../../api/queries'
import { useToast } from '../../ui/Toast'

/**
 * Says what a dialog of Team's that closes, or has gone, cannot say itself: in
 * a toast that stays until it is dismissed, whatever page or dialog is open
 * by then. Team's lists are read again, for it sends the person there.
 */
export function useTell(): (words: string, ...workspaces: string[]) => void {
  const toast = useToast()
  return (words, ...workspaces) => {
    rereadTeam(...workspaces)
    toast(words, 'info', () => true)
  }
}

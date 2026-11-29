// Throwaway web-only CI tier probe.
import type { AnswerTo, ErrorResponse, Hello } from './proto';

/** The one protocol version there is (contracts/board.md section 2.8): a node that answers
 *  `version`, or welcomes with another, must be updated together with this client. */
export const wireVersion = 4;

/** Says `hello` with the protocol version: a node that answers `version` is never asked again with
 *  a lower one (contracts/datachannel.md section 3). */
export const hello = (
  send: (req: Omit<Hello, 'id'>) => Promise<AnswerTo<'hello'> | ErrorResponse>,
  name: string,
) => send({ t: 'hello', v: wireVersion, kind: 'browser', name, addrs: [] });

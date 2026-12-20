import ky, { isHTTPError } from 'ky';

import { API_URL } from '@/shared/config';

import { parseHttpError } from './error';

export const api = ky.create({
  prefix: API_URL,
  credentials: 'include',
  retry: 0,
  headers: {
    Accept: 'application/json',
  },
  hooks: {
    beforeError: [
      async ({ error }) => {
        if (isHTTPError(error)) {
          return parseHttpError(error);
        }
        return error;
      },
    ],
  },
});

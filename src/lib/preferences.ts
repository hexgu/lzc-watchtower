import { createColorScheme, createLocalStorage, createPreference } from '@ui-sdk/core';

export const colorSchemePref = createColorScheme({
  global: true,
  storage: createLocalStorage('wt-color-scheme'),
});

export const notifyOnUpdatePref = createPreference({
  values: ['on', 'off'] as const,
  defaultValue: 'on',
  attribute: 'data-notify',
  storage: createLocalStorage('wt-notify-on-update'),
});

export const hapticsPref = createPreference({
  values: ['on', 'off'] as const,
  defaultValue: 'on',
  attribute: 'data-haptics',
  storage: createLocalStorage('wt-haptics'),
});

export const hostSnackbarPref = createPreference({
  values: ['disabled', 'enabled'] as const,
  defaultValue: 'disabled',
  attribute: 'data-host-snackbar',
  storage: createLocalStorage('wt-host-snackbar'),
});

export const appPreferences = [colorSchemePref, notifyOnUpdatePref, hapticsPref, hostSnackbarPref] as const;

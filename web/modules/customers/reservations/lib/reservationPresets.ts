import type { ErpFormPreset } from '@erp/kit/entity';

export const RESERVATION_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'lunch-two',
    label: 'Lunch for two, tomorrow at 13:00',
    category: 'Meals',
    description: 'Change the time if they ask.',
    values: { reservation_time: '@tomorrowT13:00', party_size: 2, status: 'scheduled' },
  },
  {
    id: 'dinner-two',
    label: 'Dinner for two, tomorrow at 20:00',
    category: 'Meals',
    description: 'Change the time if they ask.',
    values: { reservation_time: '@tomorrowT20:00', party_size: 2, status: 'scheduled' },
  },
  {
    id: 'family-weekend',
    label: 'Family of five, Saturday lunch',
    category: 'Meals',
    description: 'With room for a high chair.',
    values: {
      reservation_time: '@next:saturdayT13:30',
      party_size: 5,
      status: 'scheduled',
      description: 'High chairs needed:',
    },
  },
  {
    id: 'birthday',
    label: 'Birthday for eight',
    category: 'Groups',
    description: 'Waits for you to confirm. Ask about the cake.',
    values: {
      reservation_time: '@next:saturdayT19:30',
      party_size: 8,
      status: 'pending',
      description: 'Birthday. Cake: bring their own or order ours?\nAllergies:',
    },
  },
  {
    id: 'business-lunch',
    label: 'Business lunch for four',
    category: 'Groups',
    description: 'A quiet table and one bill.',
    values: {
      reservation_time: '@today+1bT12:30',
      party_size: 4,
      status: 'scheduled',
      description: 'Quiet table. One bill for the company:',
    },
  },
  {
    id: 'large-group',
    label: 'Large group, needs a deposit',
    category: 'Groups',
    description: 'Waits until the deposit arrives.',
    values: {
      reservation_time: '@today+14dT19:00',
      party_size: 15,
      status: 'pending',
      description: 'Deposit asked:\nSet menu chosen:\nFinal number due two days before.',
    },
  },
];

export const TABLE_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'window-two',
    label: 'Window tables for two',
    category: 'Inside',
    description: 'Set how many you have.',
    values: { name: 'Window tables', area: 'By the window', seat_capacity: 2, status: 'active' },
  },
  {
    id: 'main-four',
    label: 'Main room, tables for four',
    category: 'Inside',
    description: 'Set how many you have.',
    values: { name: 'Main room', area: 'Main room', seat_capacity: 4, status: 'active' },
  },
  {
    id: 'booths-six',
    label: 'Booths for six',
    category: 'Inside',
    description: 'Set how many you have.',
    values: { name: 'Booths', area: 'Main room', seat_capacity: 6, status: 'active' },
  },
  {
    id: 'bar-stools',
    label: 'Seats at the bar',
    category: 'Inside',
    description: 'Each seat is booked alone.',
    values: { name: 'Bar seats', area: 'Bar', seat_capacity: 1, status: 'active' },
  },
  {
    id: 'private-room',
    label: 'Private room',
    category: 'Special',
    description: 'One table, for groups of up to 14.',
    values: {
      name: 'Private room',
      area: 'Private room',
      table_count: 1,
      seat_capacity: 14,
      status: 'active',
      description: 'Booked as a whole.',
    },
  },
  {
    id: 'terrace',
    label: 'Terrace',
    category: 'Special',
    description: 'Switch it off when the weather turns.',
    values: {
      name: 'Terrace',
      area: 'Terrace',
      seat_capacity: 4,
      status: 'active',
      description: 'Weather permitting. We move guests inside if there is room.',
    },
  },
];

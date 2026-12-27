import type { ErpFormPreset } from '@erp/kit/entity';

export const JOB_POSTING_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'cashier',
    label: 'Cashier',
    category: 'Shop and food',
    description: 'Part-time, on the till.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Cashier',
      department: 'Sales & Retail',
      location: 'On-site',
      employment_type: 'part_time',
      description:
        'About the job\nYou are the last person our customers meet, so you leave them with a smile.\n\nWhat you will do\n- Take payments and give the right change\n- Help customers find what they need\n- Count the drawer at the end of the shift\n- Keep the counter clean and stocked\n\nWhat we look for\n- You like talking to people\n- You are careful with money\n- You can work some evenings and weekends\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'sales-associate',
    label: 'Sales associate',
    category: 'Shop and food',
    description: 'Full-time, on the shop floor.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Sales associate',
      department: 'Sales & Retail',
      location: 'On-site',
      employment_type: 'full_time',
      description:
        'About the job\nYou help people choose well and come back.\n\nWhat you will do\n- Greet customers and ask what they need\n- Explain products in plain words\n- Refill shelves and check prices\n- Take payments when it is busy\n\nWhat we look for\n- Experience in a shop, or the will to learn\n- You know how to listen\n- You can stand and move for most of the day\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'barista',
    label: 'Barista',
    category: 'Shop and food',
    description: 'Part-time, making drinks.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Barista',
      department: 'Kitchen & Production',
      location: 'On-site',
      employment_type: 'part_time',
      description:
        'About the job\nYou make good coffee, fast, and remember the regulars.\n\nWhat you will do\n- Prepare hot and cold drinks to our recipes\n- Take orders and payments\n- Clean the machine and the bar\n- Tell us when stock runs low\n\nWhat we look for\n- Barista experience is a plus, and we train you\n- You stay calm in the morning rush\n- You can start early\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'store-manager',
    label: 'Store manager',
    category: 'Shop and food',
    description: 'Full-time, runs one branch.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Store manager',
      department: 'Operations',
      location: 'On-site',
      employment_type: 'full_time',
      description:
        'About the job\nYou run the shop as if it were yours.\n\nWhat you will do\n- Plan the rota and train the team\n- Reach the sales target and keep waste low\n- Open and close the shop and check the cash\n- Solve problems customers bring to you\n\nWhat we look for\n- Two years or more leading a shop team\n- You read a sales report with ease\n- You are fair and clear with people\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'warehouse',
    label: 'Warehouse worker',
    category: 'Warehouse and delivery',
    description: 'Full-time, receiving and picking.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Warehouse worker',
      department: 'Warehouse & Logistics',
      location: 'On-site',
      employment_type: 'full_time',
      description:
        'About the job\nYou keep goods moving, from the truck to the shelf to the customer.\n\nWhat you will do\n- Check deliveries against the order\n- Put goods away and pick orders\n- Count stock and report differences\n- Keep the aisles safe and clear\n\nWhat we look for\n- You can lift and carry safely\n- You are careful with numbers\n- A forklift license is a plus\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'driver',
    label: 'Delivery driver',
    category: 'Warehouse and delivery',
    description: 'Full-time, local routes.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Delivery driver',
      department: 'Warehouse & Logistics',
      location: 'On-site',
      employment_type: 'full_time',
      description:
        'About the job\nYou bring our orders to the door, on time and in one piece.\n\nWhat you will do\n- Load the van and plan the route\n- Deliver orders and collect payments\n- Take proof of each delivery\n- Check the van every day\n\nWhat we look for\n- A valid driving license\n- You know the area or read a map well\n- You are polite at every door\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'accountant',
    label: 'Accountant',
    category: 'Office',
    description: 'Full-time, looks after the books.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Accountant',
      department: 'Finance & Accounting',
      location: 'Hybrid',
      employment_type: 'full_time',
      description:
        'About the job\nYou keep our books right and our reports on time.\n\nWhat you will do\n- Record bills, payments and payroll\n- Match the bank every week\n- Prepare the tax returns\n- Close each month and explain the numbers\n\nWhat we look for\n- A degree or certificate in accounting\n- Experience with an accounting system\n- You find mistakes and fix the cause\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'support-agent',
    label: 'Customer support agent',
    category: 'Office',
    description: 'Full-time, can be remote.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Customer support agent',
      department: 'Customer Support',
      location: 'Remote',
      employment_type: 'full_time',
      description:
        'About the job\nYou answer our customers and make their day easier.\n\nWhat you will do\n- Reply to emails, chats and calls\n- Follow each problem until it is solved\n- Write down what customers ask most\n- Suggest changes that prevent problems\n\nWhat we look for\n- You write clearly and kindly\n- You stay patient with upset people\n- A quiet place to work and a good connection\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'developer',
    label: 'Software developer',
    category: 'Office',
    description: 'Full-time, can be remote.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Software developer',
      department: 'IT',
      location: 'Remote',
      employment_type: 'full_time',
      description:
        'About the job\nYou build and look after the tools our team and customers use.\n\nWhat you will do\n- Build features from idea to release\n- Fix problems and write tests\n- Review the work of others\n- Keep our systems safe and fast\n\nWhat we look for\n- You have built things people use\n- You explain your choices in plain words\n- You learn what you do not know yet\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'internship',
    label: 'Internship',
    category: 'Starting out',
    description: 'Three months with a mentor.',
    values: {
      posted_date: '@today',
      closing_date: '@today+30d',
      name: 'Intern',
      location: 'Hybrid',
      employment_type: 'intern',
      description:
        'About the job\nYou learn how a company works by doing real tasks with a mentor.\n\nWhat you will do\n- Help the team with daily tasks\n- Take on one small project of your own\n- Present what you learned at the end\n\nWhat we look for\n- You are curious and ask questions\n- You are a student or finished recently\n- You can come at least three days a week\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
  {
    id: 'seasonal',
    label: 'Seasonal help',
    category: 'Starting out',
    description: 'For the busy months. Closes in two weeks.',
    values: {
      posted_date: '@today',
      closing_date: '@today+14d',
      name: 'Seasonal team member',
      location: 'On-site',
      employment_type: 'contract',
      description:
        'About the job\nYou join us for the busy season and get to know the shop.\n\nWhat you will do\n- Help on the shop floor and at the till\n- Wrap gifts and pack orders\n- Refill shelves\n\nWhat we look for\n- You can work evenings and weekends\n- You like a busy day\n- No experience needed\n\nHow to apply\nSend your résumé and tell us when you can start.',
    },
  },
];

export const JOB_APPLICATION_PRESETS: readonly ErpFormPreset[] = [
  {
    id: 'referred',
    label: 'Sent by an employee',
    category: 'How they came',
    description: 'Write down who, in case you pay a referral bonus.',
    values: { applied_date: '@today', description: 'Referred by:\nHow they know each other:' },
  },
  {
    id: 'walk-in',
    label: 'Left a résumé in the shop',
    category: 'How they came',
    description: 'Note your first impression while it is fresh.',
    values: {
      applied_date: '@today',
      description: 'Came in on {{@today}}.\nFirst impression:\nWhen they can start:',
    },
  },
  {
    id: 'agency',
    label: 'From an agency',
    category: 'How they came',
    description: 'Keep the agency and its fee with the application.',
    values: { applied_date: '@today', description: 'Agency and contact:\nFee agreed:' },
  },
  {
    id: 'applied-before',
    label: 'Applied before',
    category: 'How they came',
    description: 'Look at the earlier application first.',
    values: {
      applied_date: '@today',
      description: 'Applied before for:\nWhy not then:\nWhat changed:',
    },
  },
];

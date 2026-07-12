export const keyThemes = {
	dolch: {
		label: 'Modern Dolch',
		stage: '#16191d',
		stageGlow: '#23313a',
		text: '#e7e7e8',
		muted: '#92989d',
		accent: '#79d1c7',
		correct: '#a6e3a1',
		error: '#ef7d8d',
		caret: '#79d1c7',
		case: '#c5c7c8',
		plate: '#080808',
		active: { background: '#2fa658', color: '#effff3' },
		swatches: {
			base: { background: '#777b7e', color: '#e7e7e8' },
			mods: { background: '#505356', color: '#e7e7e8' },
			accent: { background: '#79d1c7', color: '#e7e7e8' },
			accent2: { background: '#ac5160', color: '#e7e7e8' }
		}
	},
	noir: {
		label: 'Noir',
		stage: '#0d1016',
		stageGlow: '#182230',
		text: '#eef4ff',
		muted: '#8492a6',
		accent: '#72b7ff',
		correct: '#8ce5b1',
		error: '#ff7e91',
		caret: '#72b7ff',
		case: '#2c3542',
		plate: '#070a0f',
		active: { background: '#3184df', color: '#f4f9ff' },
		swatches: {
			base: { background: '#334052', color: '#e5edf8' },
			mods: { background: '#202a38', color: '#b9c8da' },
			accent: { background: '#72b7ff', color: '#08121f' },
			accent2: { background: '#d15f74', color: '#fff5f7' }
		}
	},
	violet: {
		label: 'Violet Haze',
		stage: '#1a1323',
		stageGlow: '#33214a',
		text: '#f3edff',
		muted: '#aca0c0',
		accent: '#c7a6ff',
		correct: '#9ce2c4',
		error: '#ff829d',
		caret: '#c7a6ff',
		case: '#aaa3b6',
		plate: '#120d18',
		active: { background: '#8966cc', color: '#fffaff' },
		swatches: {
			base: { background: '#82768f', color: '#f3edff' },
			mods: { background: '#554a63', color: '#e3d9f2' },
			accent: { background: '#c7a6ff', color: '#241a33' },
			accent2: { background: '#cb5e79', color: '#fff4f7' }
		}
	},
	ember: {
		label: 'Ember',
		stage: '#201512',
		stageGlow: '#49251d',
		text: '#fff1e7',
		muted: '#c5a99a',
		accent: '#ffab67',
		correct: '#b9df91',
		error: '#ff7b6f',
		caret: '#ffab67',
		case: '#b7a096',
		plate: '#160c09',
		active: { background: '#d6643d', color: '#fff7f0' },
		swatches: {
			base: { background: '#8f786d', color: '#fff1e7' },
			mods: { background: '#5e4740', color: '#f1dbd0' },
			accent: { background: '#ffab67', color: '#3a170a' },
			accent2: { background: '#c75c4e', color: '#fff4ef' }
		}
	},
	mint: {
		label: 'Mint Circuit',
		stage: '#0d1d1b',
		stageGlow: '#143d36',
		text: '#e4fff8',
		muted: '#8fbab0',
		accent: '#65e3c0',
		correct: '#a3edba',
		error: '#ff8297',
		caret: '#65e3c0',
		case: '#91aaa5',
		plate: '#07120f',
		active: { background: '#2da982', color: '#effff9' },
		swatches: {
			base: { background: '#63837c', color: '#e4fff8' },
			mods: { background: '#35544e', color: '#cfebe3' },
			accent: { background: '#65e3c0', color: '#062019' },
			accent2: { background: '#ba5e74', color: '#fff5f8' }
		}
	},
	sand: {
		label: 'Warm Sand',
		stage: '#242018',
		stageGlow: '#443827',
		text: '#fff8e8',
		muted: '#c5b997',
		accent: '#e9c46a',
		correct: '#b9dc89',
		error: '#eb7d6d',
		caret: '#e9c46a',
		case: '#c9bd9d',
		plate: '#17140d',
		active: { background: '#c59135', color: '#fff9e8' },
		swatches: {
			base: { background: '#9d9278', color: '#fff8e8' },
			mods: { background: '#67604f', color: '#f2e9d5' },
			accent: { background: '#e9c46a', color: '#342600' },
			accent2: { background: '#bd6252', color: '#fff5ef' }
		}
	}
} as const;

export type KeyThemeName = keyof typeof keyThemes;
export type KeyTheme = (typeof keyThemes)[KeyThemeName];

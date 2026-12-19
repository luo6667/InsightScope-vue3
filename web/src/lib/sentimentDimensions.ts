export const sentimentDimensionLabels = {
  quality: '产品质量与稳定性',
  functionality: '功能与性能',
  usability: '界面与易用性',
  price: '价格与促销',
  service: '客服与售后',
  delivery: '物流与交付',
} as const

export const dimensionPolarityLabels = {
  pos: '正面',
  neu: '中性',
  neg: '负面',
  mixed: '褒贬并存',
} as const

export type SentimentDimension = keyof typeof sentimentDimensionLabels
export type DimensionPolarity = keyof typeof dimensionPolarityLabels
export type SentimentDimensions = Partial<Record<SentimentDimension, DimensionPolarity>>
export type SentimentDimensionCounts = Partial<
  Record<SentimentDimension, Partial<Record<DimensionPolarity, number>>>
>

export const sentimentDimensionKeys = Object.keys(sentimentDimensionLabels) as SentimentDimension[]

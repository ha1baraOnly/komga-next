import { MarqueeTitle } from '@/components/MarqueeTitle'

interface ReaderMarqueeTitleProps {
  title: string
}

export function ReaderMarqueeTitle({ title }: ReaderMarqueeTitleProps) {
  return (
    <MarqueeTitle
      text={title}
      overflow="scroll"
      as="h6"
      className="mx-2 flex-initial"
      textClassName="text-[0.95rem] font-medium"
    />
  )
}

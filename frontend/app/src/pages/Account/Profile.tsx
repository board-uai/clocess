import { ChangePassword, DeactivateAccount, Identity, MachineCredentials } from '@/pages/Account/settings'

export function Profile() {
  return (
    <section className="flex min-w-0 max-w-[1340px] flex-col gap-10">
      <h1 className="text-[clamp(40px,5vw,64px)] leading-none font-light tracking-[-0.02em] text-ink">
        your account
      </h1>

      {/* grid-cols-1 is minmax(0, 1fr), so a long email cannot widen the column */}
      <div className="grid grid-cols-1 gap-8 lg:grid-cols-2">
        <Identity />
        <ChangePassword />
      </div>

      <MachineCredentials />
      <DeactivateAccount />
    </section>
  )
}

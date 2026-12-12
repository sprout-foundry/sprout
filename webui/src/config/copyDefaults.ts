/**
 * Default copy table, split from config/copy.ts to keep that file focused on
 * the resolution API. Every key carries today's exact English text as its
 * default, so the default build renders byte-for-byte what it did before —
 * only an embedding that installs overrides sees different wording.
 *
 * Keys fall into two groups: the primary chrome keys (app/mode-switcher/nav/
 * empty-state/primary actions) that have been here since the seam was added,
 * and migrated keys for inline display strings in components/views/constants.
 * The table is frozen: this is the shipped contract, asserted key-by-key in
 * copy.test.ts.
 */

/** Every copy key. Complete union, so a typo is a compile error. */
export type CopyKey =
  | 'app.name'
  | 'modeSwitcher.label'
  | 'nav.git'
  | 'nav.files'
  | 'nav.search'
  | 'nav.automations'
  | 'nav.settings'
  | 'nav.logs'
  | 'home.title'
  | 'home.work'
  | 'home.account'
  | 'home.backToProject'
  | 'home.dashboard'
  | 'home.tasks'
  | 'home.workspaces'
  | 'home.billing'
  | 'home.team'
  | 'home.runners'
  | 'home.settings'
  | 'home.admin'
  | 'welcome.title'
  | 'welcome.subtitle'
  | 'welcome.pickerTitle'
  | 'welcome.pickerSubtitle'
  | 'chat.welcome'
  | 'chat.welcomeHint'
  | 'chat.offlineTitle'
  | 'chat.offlineDescription'
  | 'chat.noProvider'
  | 'chat.noProviderHint'
  | 'chat.openRepo'
  | 'chat.openRepoHint'
  | 'chat.projectRepoOpening'
  | 'chat.projectRepoFailed'
  | 'chat.projectRepoNeedsGit'
  | 'action.connectGit'
  | 'action.tryAgain'
  | 'workspace.none'
  | 'action.retryConnection'
  | 'action.configureProvider'
  | 'action.open'
  | 'action.newProject'
  | 'action.chooseRepo'
  | '0.checked'
  | '0.indexedfiles.length'
  | '0.matchingsubs.section.subsections'
  | '0.nonechecked'
  | '0.stack.stack.length.1.containerendline'
  | '1.1.actual.size'
  | '1.also.renders.a.per.subcommand'
  | '1.also.renders.a.per.subcommand.2'
  | '1.availablemodels.modelstate.finalavailablem'
  | '3.add.your.api.key'
  | 'about.alert'
  | 'about.sprout'
  | 'active.tools'
  | 'activity'
  | 'activity.unread.unread'
  | 'add.a.project'
  | 'add.a.project.folder.from.a.repository'
  | 'add.credential'
  | 'add.env.var'
  | 'add.fix.instructions.optional'
  | 'add.header'
  | 'add.new.key'
  | 'add.override'
  | 'add.provider'
  | 'add.repository'
  | 'add.server'
  | 'add.stored.key'
  | 'add.to.pool'
  | 'adding'
  | 'agent.change'
  | 'agent.change.name'
  | 'agent.session.change'
  | 'ai.assistance.trailer'
  | 'all.done'
  | 'all.providers.shown.above.tap.one.to.select'
  | 'all.saved.conversations.in.this.project.fold'
  | 'all.time'
  | 'allowed.paths'
  | 'always.prompt.before.this.command.overrides'
  | 'an.error.occurred.while.checking.for.updates'
  | 'an.error.occurred.while.deferring.the.update'
  | 'an.error.occurred.while.installing.the.updat'
  | 'an.update.is.queued.and.will.be.installed.wh'
  | 'api.base.url'
  | 'api.key'
  | 'api.key.2'
  | 'api.key.for'
  | 'api.key.saved'
  | 'api.key.source'
  | 'api.key.validated'
  | 'api.timeouts'
  | 'apply.hotkey.preset'
  | 'applying.fixes'
  | 'approve.run'
  | 'approve.workflow'
  | 'are.never.overridable'
  | 'args.comma.separated'
  | 'args.space.separated'
  | 'as.your.cloud.task'
  | 'ask.for.code.help.or.analysis'
  | 'ask.the.agent.about.this.change'
  | 'assisted.by.trailer'
  | 'attach.to.terminal'
  | 'audit.log.directory'
  | 'auto'
  | 'auto.approve.every.file.under.this.folder.fo'
  | 'auto.detect'
  | 'auto.discover.servers'
  | 'auto.entry.name'
  | 'auto.execute.detected.commands'
  | 'auto.start.servers'
  | 'auto.the.platform.chooses.the.model'
  | 'auto.update.is.not.available.in.this.environ'
  | 'automation.tabs'
  | 'automations'
  | 'available.models'
  | 'available.responses'
  | 'back.to.history'
  | 'back.to.project'
  | 'backend.ready'
  | 'background.tasks'
  | 'background.tasks.2'
  | 'backup'
  | 'base.reference.optional'
  | 'bearer'
  | 'best.for.simple.tasks.edits.and.offline.work'
  | 'billing.type'
  | 'binary.path'
  | 'blank.no.starter'
  | 'blocked.by.browser'
  | 'boundary.trailing.only'
  | 'branch.name'
  | 'brew.install.gopls'
  | 'browse.commits.and.file.history'
  | 'browser.limitation.reached'
  | 'bump.this.session.to.permissive.no.more.high'
  | 'bumps.this.session.to.the'
  | 'cancel'
  | 'cancel.update.installation'
  | 'case.sensitive'
  | 'change.provider'
  | 'change.provider.model.or.api.key.via.guided'
  | 'chat.messages'
  | 'check.for.updates'
  | 'checked.out'
  | 'checked.out.2'
  | 'checking.for.updates'
  | 'checking.out'
  | 'checkout.failed'
  | 'choose.a.model'
  | 'chunk.timeout.s'
  | 'clear'
  | 'clear.conversation'
  | 'clear.excludes'
  | 'clear.filter'
  | 'clear.filter.esc'
  | 'clear.override.and.revert.to.inherited.value'
  | 'clear.search'
  | 'clear.terminal'
  | 'clear.the.messages.in.name'
  | 'click.again.to.confirm.deletion'
  | 'click.an.option.to.submit'
  | 'click.to.change.whitespace.rendering.none.bounda'
  | 'clone.from.github'
  | 'cloning.repo.and.preparing.shell'
  | 'close'
  | 'close.all.chat.sessions.except.the.active.one'
  | 'close.all.chats'
  | 'close.all.editors'
  | 'close.all.tabs'
  | 'close.dialog'
  | 'close.diff'
  | 'close.editor'
  | 'close.editor.2'
  | 'close.keyboard.shortcuts'
  | 'close.markdown.preview'
  | 'close.mockup'
  | 'close.other.editors'
  | 'close.other.tabs'
  | 'close.other.tabs.in.split'
  | 'close.pane'
  | 'close.pinned.chat'
  | 'close.search'
  | 'close.sidebar'
  | 'close.tool.details'
  | 'close.without.saving'
  | 'code'
  | 'code.completions'
  | 'code.review'
  | 'collapse.all'
  | 'collapse.panel'
  | 'collapse.pool'
  | 'collapse.sidebar'
  | 'collapse.task.list'
  | 'collapse.terminal'
  | 'collapse.unchanged'
  | 'collapse.unchanged.regions'
  | 'column.and'
  | 'command.output.stream'
  | 'command.palette'
  | 'command.policies'
  | 'commit.message'
  | 'commit.message.generation'
  | 'commit.review'
  | 'compaction.ceiling.tokens'
  | 'compaction.keeps.share'
  | 'computer.use'
  | 'computer.use.gives.the.ai.direct'
  | 'confirm'
  | 'confirm.action'
  | 'confirm.running.a.cloud.task'
  | 'confirm.running.this.command.on.another.mach'
  | 'connected.successfully'
  | 'connection.state'
  | 'context.display'
  | 'context.engine'
  | 'context.mode'
  | 'context.usage'
  | 'conversation'
  | 'conversation.history'
  | 'conversations'
  | 'copied'
  | 'copy'
  | 'copy.absolute.path'
  | 'copy.active.file.path.absolute'
  | 'copy.active.file.path.relative'
  | 'copy.commit.message'
  | 'copy.diff'
  | 'copy.failed'
  | 'copy.file.path'
  | 'copy.line.text'
  | 'copy.link'
  | 'copy.on.select'
  | 'copy.relative.path'
  | 'cost.control'
  | 'couldn.t.clone.repository'
  | 'create.a.worktree.to.run.isolated.chats.for'
  | 'create.branch'
  | 'create.git.worktree'
  | 'create.pull.request'
  | 'creates.a.github.repository.in.your.account'
  | 'creating.chat'
  | 'credential'
  | 'credential.already.configured.for.this.provi'
  | 'credential.deleted'
  | 'credential.is.configured'
  | 'credential.is.not.configured'
  | 'credentials'
  | 'credentials.2'
  | 'credentials.already.configured'
  | 'credentials.saved'
  | 'current.branch'
  | 'current.provider'
  | 'customize.your.editor'
  | 'cut'
  | 'cycle.indent.size'
  | 'cycle.whitespace.rendering'
  | 'default.action'
  | 'default.model'
  | 'default.model.2'
  | 'default.provider'
  | 'default.subagent'
  | 'defer.update.installation'
  | 'delete'
  | 'delete.chat'
  | 'delete.chat.and.worktree'
  | 'delete.conversation'
  | 'delete.credential'
  | 'delete.custom.provider'
  | 'delete.name.and.its.messages'
  | 'delete.provider'
  | 'delete.server'
  | 'delete.stored.credential'
  | 'denied.commands'
  | 'denied.paths'
  | 'deploy.history'
  | 'deploy.status'
  | 'deselect.all.items'
  | 'desktop.notifications'
  | 'detailed.guidance'
  | 'dev.space.status'
  | 'dev.spaces.unavailable'
  | 'disable.update.check'
  | 'discard.file.changes'
  | 'discard.your.edits.and.restore.the.diff.view'
  | 'disconnected.from.sprout'
  | 'dismiss'
  | 'dismiss.busy.notice'
  | 'dismiss.command.output'
  | 'dismiss.sync.status'
  | 'dismiss.this.summary'
  | 'dismiss.update.notification'
  | 'dismiss.welcome.tab'
  | 'document.outline'
  | 'documentation'
  | 'download.canceled'
  | 'download.every.saved.conversation.in.this.pr'
  | 'download.failed'
  | 'download.this.conversation.as.markdown.html'
  | 'download.visible.logs.as.json'
  | 'download.visible.logs.as.text'
  | 'downloading.click.to.cancel'
  | 'downloading.update'
  | 'drag.to.resize'
  | 'drag.to.resize.terminal'
  | 'drop.files.to.open'
  | 'e.g.focus.only.on.the.error.handling.issues'
  | 'each.row.shows.where.its.persona.came.from'
  | 'edit'
  | 'edit.api.key'
  | 'edit.keyboard.shortcuts'
  | 'edit.provider'
  | 'edit.server'
  | 'edit.your.bindings'
  | 'editor'
  | 'editor.display.preferences.this.session.only'
  | 'editor.preferences.not.available'
  | 'editor.reset.zoom'
  | 'editor.zoom.in'
  | 'editor.zoom.out'
  | 'elements.with.the.shared.collapsible.primiti'
  | 'enable.auto.resume'
  | 'enable.desktop.notifications'
  | 'enter.api.key'
  | 'enter.model.name'
  | 'enter.new.api.key'
  | 'enter.password'
  | 'enter.to.submit.shift.enter.for.newline'
  | 'environment.variable'
  | 'environment.variable.name'
  | 'environment.variables'
  | 'error'
  | 'error.details'
  | 'error.in.name'
  | 'every.file.changed.in.this.turn.and.every.la'
  | 'excluding'
  | 'exited'
  | 'expand.all'
  | 'expand.panel'
  | 'expand.pool'
  | 'expand.sidebar'
  | 'expand.task.list'
  | 'expand.terminal'
  | 'expand.unchanged.regions'
  | 'experimental'
  | 'export.all'
  | 'export.diagnostics'
  | 'export.this.conversation'
  | 'exporting'
  | 'external.paths'
  | 'extra.large'
  | 'failed.to.add.key.to.pool'
  | 'failed.to.defer.update'
  | 'failed.to.delete.credential'
  | 'failed.to.load.credentials'
  | 'failed.to.load.key.pool'
  | 'failed.to.remove.key.from.pool'
  | 'failed.to.save.api.key'
  | 'file'
  | 'file.browse.error'
  | 'file.browser'
  | 'file.changed.externally'
  | 'file.changed.on.disk.click.to.reload.from.di'
  | 'file.deleted'
  | 'file.deleted.with.unsaved.changes'
  | 'file.drop.zone.active'
  | 'files'
  | 'files.loaded.into.the.browser'
  | 'files.to.stage.for.commit'
  | 'filter.by.path'
  | 'filter.changed.files'
  | 'filter.changed.files.by.path'
  | 'filter.commits'
  | 'filter.custom.providers'
  | 'filter.language.servers'
  | 'filter.languages'
  | 'filter.models'
  | 'filter.models.2'
  | 'filter.repositories'
  | 'filter.repositories.2'
  | 'filter.settings'
  | 'filter.settings.ctrl.k'
  | 'filter.skills'
  | 'filter.symbols'
  | 'filter.symbols.2'
  | 'find'
  | 'find.all.references'
  | 'find.and.replace'
  | 'fit.to.window'
  | 'fix.result'
  | 'fix.session'
  | 'fix.workflow.logs'
  | 'fix.workflow.metadata'
  | 'flag.value'
  | 'focus.editor.split.1'
  | 'focus.editor.split.2'
  | 'focus.editor.split.3'
  | 'focus.editor.split.4'
  | 'focus.editor.split.5'
  | 'focus.editor.split.6'
  | 'focus.next.tab'
  | 'focus.previous.tab'
  | 'focus.tab.1'
  | 'focus.tab.2'
  | 'focus.tab.3'
  | 'focus.tab.4'
  | 'focus.tab.5'
  | 'focus.tab.6'
  | 'focus.tab.7'
  | 'focus.tab.8'
  | 'focus.tab.9'
  | 'font.size'
  | 'fork.from.here'
  | 'format.document'
  | 'format.document.2'
  | 'format.document.shift.alt.f'
  | 'format.model.name.context.size.separated.by'
  | 'full.default'
  | 'general'
  | 'generate.commit.message'
  | 'git.push'
  | 'git.safety'
  | 'global.infrastructure.config.config.sprout'
  | 'global.saved.in.config.sprout.applies.everyw'
  | 'go.to.file'
  | 'go.to.symbol.in.file'
  | 'go.to.symbol.in.workspace'
  | 'go.typescript.python'
  | 'heartbeat.seconds'
  | 'help'
  | 'hide.other.providers'
  | 'hide.replace'
  | 'high.priority'
  | 'history.scope'
  | 'home'
  | 'home.dashboard.tasks.account'
  | 'hotkeys.updated'
  | 'how.the.agent.behaves.this.session'
  | 'http.remote.url'
  | 'import.failed'
  | 'import.vscode.theme'
  | 'in.the.app.is.the'
  | 'info'
  | 'inherit'
  | 'initial.run'
  | 'inlay.hints'
  | 'input.required'
  | 'install'
  | 'install.hint'
  | 'install.name.offline.access'
  | 'install.new.skill'
  | 'install.update.now'
  | 'installing.update'
  | 'instructions.here.will.guide.the.fix.alongsi'
  | 'internal.server.error'
  | 'invalid.repository'
  | 'key.added.to.pool'
  | 'key.removed.from.pool'
  | 'keyboard.shortcuts'
  | 'kill.task'
  | 'language.ids.comma.separated'
  | 'language.servers'
  | 'languages'
  | 'last.1.day'
  | 'last.30.days'
  | 'last.7.days'
  | 'last.deploy'
  | 'learn.how.to.use.sprout'
  | 'leave.empty.to.keep.current'
  | 'leave.empty.to.use.default.model'
  | 'list'
  | 'live.url'
  | 'live.version'
  | 'load.more.commits'
  | 'loading'
  | 'loading.2'
  | 'loading.available.models'
  | 'loading.commit.details'
  | 'loading.commit.history'
  | 'loading.credentials'
  | 'loading.credentials.2'
  | 'loading.credentials.3'
  | 'loading.diff'
  | 'loading.file'
  | 'loading.files'
  | 'loading.files.2'
  | 'loading.models'
  | 'loading.provider.info'
  | 'loading.provider.info.2'
  | 'loading.provider.options'
  | 'loading.provider.options.2'
  | 'loading.providers'
  | 'loading.repositories'
  | 'loading.sessions'
  | 'loading.settings'
  | 'loading.settings.2.2'
  | 'loading.tasks'
  | 'loading.workflows'
  | 'loading.worktrees'
  | 'loading.worktrees.2'
  | 'local.llm'
  | 'location.switcher'
  | 'logs'
  | 'logs.are.written.to'
  | 'low.context'
  | 'low.priority'
  | 'manage.credentials'
  | 'match.case'
  | 'match.case.aa'
  | 'max.context.tokens'
  | 'max.risk.level'
  | 'maximum.parallel.subagents'
  | 'mcp.configuration'
  | 'mcp.servers'
  | 'medium.priority'
  | 'model'
  | 'model.downloaded.and.ready'
  | 'model.optional'
  | 'model.selection.required'
  | 'modifies'
  | 'more.options'
  | 'move.down'
  | 'move.to.split'
  | 'move.up'
  | 'navigate.enter.select.esc.close'
  | 'navigation'
  | 'new'
  | 'new.chat'
  | 'new.chat.2'
  | 'new.chat.in.worktree'
  | 'new.chat.in.worktree.2'
  | 'new.conversation'
  | 'new.file'
  | 'new.name.for.this.conversation'
  | 'new.project'
  | 'new.project.2'
  | 'new.terminal'
  | 'new.terminal.session'
  | 'newest.commit'
  | 'next.match'
  | 'next.older.commit'
  | 'next.step'
  | 'next.tab'
  | 'no.api.key.no.network.zero.cost'
  | 'no.automation.workflows.available'
  | 'no.background.tasks.running'
  | 'no.branch'
  | 'no.changes'
  | 'no.commits.found'
  | 'no.commits.match'
  | 'no.credential.configured.save.a.key.first'
  | 'no.custom.providers.configured'
  | 'no.files.changed.in.this.commit'
  | 'no.git.in.browser.mode.use.repo.import.inste'
  | 'no.git.repository'
  | 'no.git.worktrees.found'
  | 'no.image.loaded'
  | 'no.instances.available'
  | 'no.language.server.overrides'
  | 'no.limit'
  | 'no.logs.yet'
  | 'no.matching.conversations'
  | 'no.matching.languages'
  | 'no.matching.models'
  | 'no.matching.symbols'
  | 'no.mcp.servers.configured'
  | 'no.mockup.yet'
  | 'no.model.downloaded.yet'
  | 'no.models.available'
  | 'no.models.loaded'
  | 'no.open.tabs'
  | 'no.output.captured'
  | 'no.personas.available'
  | 'no.project.folder'
  | 'no.providers.available'
  | 'no.providers.in.priority.list'
  | 'no.providers.match'
  | 'no.providers.with.credentials.configured'
  | 'no.query'
  | 'no.recent.project.folders.yet'
  | 'no.recent.projects'
  | 'no.recent.sessions'
  | 'no.references.found'
  | 'no.repositories.match'
  | 'no.repository'
  | 'no.results.found'
  | 'no.review.generated.yet'
  | 'no.rules.yet'
  | 'no.saved.conversations.in.this.project.folde'
  | 'no.saved.conversations.in.this.project.folde.2'
  | 'no.servers.match'
  | 'no.sessions.running'
  | 'no.settings.match'
  | 'no.shortcuts.configured.yet'
  | 'no.skills.configured'
  | 'no.skills.installed.yet'
  | 'no.stored.credential.to.delete'
  | 'no.sub.folders.here'
  | 'no.symbols.found'
  | 'no.textual.changes'
  | 'no.tracked.changes.in.this.time.window'
  | 'not.asked.yet'
  | 'not.configured'
  | 'not.downloaded.yet'
  | 'not.recommended'
  | 'nothing.to.commit.edit.a.file.to.get.started'
  | 'now.sits.inside.the'
  | 'offline.mode'
  | 'oldest.commit'
  | 'on.boot'
  | 'open.a.file'
  | 'open.a.file.or.tab'
  | 'open.a.repository'
  | 'open.a.repository.2'
  | 'open.command.palette'
  | 'open.file'
  | 'open.file.2'
  | 'open.in.file.list'
  | 'open.live.preview.svg.html'
  | 'open.log.folder'
  | 'open.navigation'
  | 'open.provider.setup'
  | 'open.terminal'
  | 'open.this.deploy'
  | 'optional.description'
  | 'optional.heartbeat.interval.in.seconds'
  | 'optional.max.spend.cap.in.usd'
  | 'or.accept.a'
  | 'original.content.not.captured'
  | 'original.content.was.pruned.or.not.captured'
  | 'original.reply'
  | 'output.verbosity'
  | 'overall.timeout.s'
  | 'override.inherited.value.with.a.custom.selec'
  | 'parallel.subagents'
  | 'password.required'
  | 'paste'
  | 'paste.api.key'
  | 'paste.the.credential'
  | 'paste.the.value.it.is.stored.securely.never'
  | 'pattern.rules'
  | 'permission.status'
  | 'persist.this.exact.command.to.your.allowlist'
  | 'pick.a.starter.skill'
  | 'pin.tab'
  | 'please.enter.a.key.value'
  | 'please.enter.an.api.key'
  | 'please.select.a.different.model.to'
  | 'plugin.panels'
  | 'preferences'
  | 'preparing.diff'
  | 'preparing.diff.view'
  | 'press.primary.p.to.search.and.open.files'
  | 'preview.features.use.at.your.own.risk'
  | 'preview.only'
  | 'previous.match'
  | 'previous.newer.commit'
  | 'previous.tab'
  | 'primary.agent'
  | 'primitive.the.legacy'
  | 'private.repository'
  | 'pro.tip'
  | 'processing.request'
  | 'project.folder'
  | 'project.folder.allowlist'
  | 'project.folder.scoped.saved.in.this.project.fold'
  | 'project.folder.security.policy'
  | 'project.home'
  | 'projects'
  | 'provider'
  | 'provider.model'
  | 'provider.optional'
  | 'provider.priority'
  | 'pull.from.upstream'
  | 'push.to.upstream'
  | 'quantized.models.use.2.20.gb.of.disk.space.d'
  | 'query.completed'
  | 'quick.actions'
  | 'reasoning.effort'
  | 'recent.project.folders'
  | 'redo'
  | 'reference.counts'
  | 'refresh'
  | 'refresh.background.tasks'
  | 'refresh.git.status'
  | 'refresh.project.folder.data'
  | 'refresh.system.prompt.on.model.change'
  | 'refresh.what.changed'
  | 'refresh.worktrees'
  | 'reload.from.disk'
  | 'reload.page'
  | 'reloaded.from.disk'
  | 'remove.from.priority.list'
  | 'remove.header'
  | 'remove.imported.theme'
  | 'remove.key'
  | 'remove.override'
  | 'remove.rule'
  | 'remove.this.imported.theme'
  | 'remove.worktree'
  | 'rename'
  | 'rename.conversation'
  | 'render.whitespace'
  | 'replace'
  | 'replace.all'
  | 'replace.failed'
  | 'replace.with'
  | 'report.issue'
  | 'repository.name'
  | 'repository.to.open'
  | 'repository.to.open.github.owner.name.or.a.github'
  | 'reset.saved.layout'
  | 'reset.to.default'
  | 'resize.outline'
  | 'resize.sidebar'
  | 'resize.terminal'
  | 'resource.directory'
  | 'resource.storage'
  | 'resources'
  | 'restore.conversation'
  | 'restore.file'
  | 'restore.this.turn.and.all.later.turns'
  | 'restore.this.turn.u2019s.files'
  | 'retry.connection'
  | 'reveal.active.file.in.explorer'
  | 'reveal.tab'
  | 'revert.all'
  | 'revert.all.changes.the.agent.made.this.sessi'
  | 'revert.failed'
  | 'revert.from.here'
  | 'revert.this.file'
  | 'revert.this.turn'
  | 'review.carefully'
  | 'review.fix.logs'
  | 'review.fix.result'
  | 'review.metadata'
  | 'review.summary'
  | 'review.warning.metadata'
  | 'review.warnings'
  | 'risk.profile'
  | 'rm.rf.sudo.rm'
  | 'role.models'
  | 'roll.back'
  | 'roll.back.to.the.deploy.before.this.one'
  | 'rolled.back'
  | 'rows.count'
  | 'run.commands.and.shell.scripts'
  | 'run.workflow'
  | 'running'
  | 'running.review'
  | 'runs.fully.on.device.no.api.key.no.network.r'
  | 'runtime.this.browser.session.only.not.persisted'
  | 'safe.to.approve'
  | 'save'
  | 'save.all'
  | 'save.all.files'
  | 'save.all.files.2'
  | 'save.current.file'
  | 'save.failed'
  | 'save.failed.2'
  | 'save.file'
  | 'save.to.disk'
  | 'saving'
  | 'scope.global'
  | 'scope.project.folder'
  | 'scope.runtime'
  | 'scope.session'
  | 'scroll.to.bottom'
  | 'search'
  | 'search.2'
  | 'search.conversations'
  | 'search.conversations.2'
  | 'search.failed'
  | 'search.in.terminal'
  | 'search.in.terminal.2'
  | 'search.options'
  | 'searching'
  | 'searching.2'
  | 'secret.value'
  | 'section.agent'
  | 'section.environment'
  | 'section.experimental'
  | 'security.approval.required'
  | 'security.approval.required.2'
  | 'security.concern.detected'
  | 'select.1.file'
  | 'select.all'
  | 'select.all.items.shift.click.a.section.to.select'
  | 'select.at.least.one.file'
  | 'select.language.mode'
  | 'select.provider.to.add'
  | 'selected.count'
  | 'sending'
  | 'server.added'
  | 'server.already.running'
  | 'server.deleted'
  | 'server.id'
  | 'server.started'
  | 'server.updated'
  | 'service.unavailable'
  | 'session.cost'
  | 'session.details'
  | 'session.forked'
  | 'session.not.found'
  | 'session.scoped.applies.to.this.chat.session.only'
  | 'set.up.sprout'
  | 'settings'
  | 'settings.for.this.project.directory'
  | 'shell.command.detection'
  | 'show.all'
  | 'show.all.commands'
  | 'show.details'
  | 'show.more.files'
  | 'show.other.providers'
  | 'show.project.sidebar'
  | 'show.replace'
  | 'showing.last'
  | 'showing.last.count'
  | 'showing.up.to.files'
  | 'side.by.side.view'
  | 'sidebar.navigation'
  | 'sign.out'
  | 'sign.out.failed'
  | 'signed.in.with.a.stored.token'
  | 'signing.out'
  | 'since'
  | 'skip.confirmation.prompt'
  | 'so.users'
  | 'something.went.wrong'
  | 'source.control'
  | 'source.control.isn.t.available'
  | 'split.editor.horizontal'
  | 'split.editor.horizontally'
  | 'split.editor.vertical'
  | 'split.horizontally'
  | 'split.terminal.horizontal'
  | 'split.terminal.horizontally'
  | 'split.terminal.horizontally.2'
  | 'split.terminal.vertical'
  | 'split.terminal.vertically'
  | 'split.terminal.vertically.2'
  | 'split.vertically'
  | 'sprout.version'
  | 'sprout.will.restart.to.apply.the.update'
  | 'stage.file'
  | 'stage.files.then.run.review.from.the.git.sid'
  | 'start.chat'
  | 'starting'
  | 'starting.the.editor'
  | 'stdio.local.command'
  | 'step.progress'
  | 'still.takes.precedence.when.present'
  | 'stop.session'
  | 'stopped'
  | 'stored.in.credential.manager'
  | 'sub.sections'
  | 'subagent.output'
  | 'subagent.overrides'
  | 'subscription.flat.rate.included'
  | 'subsection.advanced'
  | 'subsection.display'
  | 'subsection.github'
  | 'subsection.notifications'
  | 'subsection.providers'
  | 'subsection.security'
  | 'subsection.skills'
  | 'subsection.subagents'
  | 'success'
  | 'suggested.prompt'
  | 'supports.vision'
  | 'switch.mode'
  | 'switch.project.folder'
  | 'switch.to.chat'
  | 'switch.to.chat.2'
  | 'switch.to.editor'
  | 'switch.to.editor.2'
  | 'switch.to.git'
  | 'switch.to.git.2'
  | 'switch.to.worktree'
  | 'switch.worktree'
  | 'system.prompt'
  | 'tasks.created.by.the.agent.will.appear.here'
  | 'terminal'
  | 'terminal.console'
  | 'terminal.not.available.in.this.project.folder'
  | 'test.connection'
  | 'test.notification.desktop.notifications.are.work'
  | 'testing.connection'
  | 'the.browser.terminal.runs.commands.in.a.wasm'
  | 'the.change.applies.immediately.and.is.saved'
  | 'the.files.changed.in.this.turn'
  | 'the.value.is.never.visible.in.the.conversati'
  | 'theme.pack'
  | 'thinking'
  | 'this.chat.s.usage'
  | 'this.directory.is.empty'
  | 'this.project.folder.has.no.git.backend'
  | 'this.project.folder.is.not.a.git.repository'
  | 'this.will.permanently.delete.the.chat.sessio'
  | 'this.will.permanently.delete.the.chat.sessio.2'
  | 'this.workflow.requires.confirmation.before.i'
  | 'timed.out'
  | 'to.make.this.persistent'
  | 'to.open.the.command.palette.and.search.for.any.command.or.file'
  | 'toggle.audit.gap.1.migrated'
  | 'toggle.file.explorer'
  | 'toggle.format.on.save'
  | 'toggle.inlay.hints'
  | 'toggle.linked.scrolling'
  | 'toggle.markdown.preview'
  | 'toggle.markdown.preview.2'
  | 'toggle.minimap'
  | 'toggle.pin.tab'
  | 'toggle.preview.panel'
  | 'toggle.preview.panel.2'
  | 'toggle.reference.counts'
  | 'toggle.relative.line.numbers'
  | 'toggle.sidebar'
  | 'toggle.signature.help'
  | 'toggle.terminal'
  | 'toggle.word.wrap'
  | 'tool.output'
  | 'total.tokens'
  | 'tree'
  | 'try.again'
  | 'type.a.project.folder.path.and.press.enter'
  | 'type.to.replace'
  | 'type.your.answer'
  | 'ui.size'
  | 'undo'
  | 'unified.diff'
  | 'unified.view'
  | 'unknown.error'
  | 'unpin.tab'
  | 'unsaved.changes'
  | 'unsaved.changes.in'
  | 'unsaved.edits.in.this.diff'
  | 'unstage.file'
  | 'untitled'
  | 'update.available'
  | 'update.cancelled'
  | 'update.check'
  | 'update.deferred'
  | 'update.failed'
  | 'update.installation.has.been.cancelled'
  | 'update.installation.is.not.available'
  | 'update.will.be.installed.on.next.quit'
  | 'update.will.be.installed.when.you.quit.sprou'
  | 'upgrade.to.a.dev.space.with.real.compute.per'
  | 'upload.failed'
  | 'usage.billing'
  | 'use.regex'
  | 'use.regular.expression'
  | 'user.input.required'
  | 'value.inherited.from.a.higher.scope'
  | 'via.the'
  | 'view'
  | 'view.diff'
  | 'view.diff.and'
  | 'view.git.history'
  | 'visiblecounts.section.id.visiblecounts.secti'
  | 'vision.model.optional'
  | 'vs.code'
  | 'warning'
  | 'web.search'
  | 'websocket.disconnected.events.will.resume.on'
  | 'what.changed'
  | 'whole.word'
  | 'workflows'
  | 'working'
  | 'working.directory'
  | 'working.tree.clean'
  | 'working.tree.files'
  | 'worktree.path'
  | 'yes.restore'
  | 'zoom.in'
  | 'zoom.out';

/**
 * The default English text. This is the contract the UI ships with: every key's
 * value here is asserted in copy.test.ts so a future edit cannot silently
 * change the default UI.
 */
export const DEFAULT_COPY: Readonly<Record<CopyKey, string>> = Object.freeze({
  'app.name': 'sprout',
  'modeSwitcher.label': 'Switch mode',
  'nav.git': 'Git',
  'nav.files': 'Files',
  'nav.search': 'Search',
  'nav.automations': 'Automations',
  'nav.settings': 'Settings',
  'nav.logs': 'Logs',
  'home.title': 'Home',
  'home.work': 'Work',
  'home.account': 'Account',
  'home.backToProject': 'Back to {project}',
  'home.dashboard': 'Dashboard',
  'home.tasks': 'Tasks',
  'home.workspaces': 'Workspaces',
  'home.billing': 'Usage & billing',
  'home.team': 'Team',
  'home.runners': 'Runners',
  'home.settings': 'Settings',
  'home.admin': 'Admin',
  'welcome.title': 'Welcome to sprout',
  'welcome.subtitle': 'Your AI-powered code editor',
  'welcome.pickerTitle': 'Welcome to Sprout!',
  'welcome.pickerSubtitle': 'Ask the AI to create files, or use the Files tab to get started.',
  'chat.welcome': "Welcome to sprout! I'm ready to help you with code analysis, editing, and more.",
  'chat.welcomeHint': 'Try asking: "Show me the project structure" or "Find the main function"',
  'chat.offlineTitle': 'No Server Connection',
  'chat.offlineDescription':
    'Chat requires a connection to your Sprout server. Your editor and terminal remain available while offline.',
  'chat.noProvider': 'No AI provider configured',
  'chat.noProviderHint':
    'AI features require a provider to be set up. The editor, terminal, file tree, and git panels are fully functional without one.',
  'chat.openRepo': 'Open a repository to get started',
  'chat.openRepoHint':
    'The agent works on the repository you open. Public GitHub repositories work without connecting an account.',
  'chat.projectRepoOpening': "Opening the project's repository…",
  'chat.projectRepoFailed': "This project's repository couldn't be opened",
  'chat.projectRepoNeedsGit': "Its git host isn't connected for your account, or the connection needs renewing.",
  'action.connectGit': 'Connect your git host',
  'action.tryAgain': 'Try again',
  'workspace.none': 'No repository open',
  'action.retryConnection': 'Retry Connection',
  'action.configureProvider': 'Configure Provider',
  'action.open': 'Open',
  'action.newProject': 'Start a new project',
  'action.chooseRepo': 'Choose from your repositories',
  '0.checked': '0 && checked',
  '0.indexedfiles.length': '0 && indexedFiles.length',
  '0.matchingsubs.section.subsections': '0 ? matchingSubs : section.subsections,',
  '0.nonechecked': '0 && !noneChecked',
  '0.stack.stack.length.1.containerendline': '0 && stack[stack.length - 1].containerEndLine',
  '1.1.actual.size': '1:1 actual size',
  '1.also.renders.a.per.subcommand': '1, also renders a per-subcommand',
  '1.also.renders.a.per.subcommand.2': '1 also renders a per-subcommand',
  '1.availablemodels.modelstate.finalavailablem': '1 ? availableModels : modelState.finalAvailableModels',
  '3.add.your.api.key': '3. Add your API key',
  'about.alert': 'sprout WebUI\nVersion {version}\n\nA modern, keyboard-accessible code editor.',
  'about.sprout': 'About sprout',
  'active.tools': 'Active tools',
  activity: 'Activity',
  'activity.unread.unread': 'Activity ({unread} unread)',
  'add.a.project': 'Add a project',
  'add.a.project.folder.from.a.repository': 'Add a project folder from a repository',
  'add.credential': 'Add credential',
  'add.env.var': 'Add env var',
  'add.fix.instructions.optional': 'Add fix instructions (optional)',
  'add.header': 'Add header',
  'add.new.key': 'Add New Key',
  'add.override': 'Add override',
  'add.provider': 'Add provider',
  'add.repository': 'Add repository',
  'add.server': 'Add server',
  'add.stored.key': 'Add stored key',
  'add.to.pool': 'Add to Pool',
  adding: 'Adding…',
  'agent.change': 'Agent Change',
  'agent.change.name': 'Agent change: {name}',
  'agent.session.change': 'Agent session change',
  'ai.assistance.trailer': 'AI-assistance trailer',
  'all.done': 'All done',
  'all.providers.shown.above.tap.one.to.select': 'All providers shown above. Tap one to select it.',
  'all.saved.conversations.in.this.project.fold':
    'All saved conversations in this project folder are empty — nothing to export.',
  'all.time': 'All time',
  'allowed.paths': 'Allowed paths',
  'always.prompt.before.this.command.overrides':
    'Always prompt before this command — overrides risk profile auto-approve',
  'an.error.occurred.while.checking.for.updates': 'An error occurred while checking for updates',
  'an.error.occurred.while.deferring.the.update': 'An error occurred while deferring the update',
  'an.error.occurred.while.installing.the.updat': 'An error occurred while installing the update',
  'an.update.is.queued.and.will.be.installed.wh': 'An update is queued and will be installed when you quit Sprout.',
  'api.base.url': 'API Base URL',
  'api.key': 'API key',
  'api.key.2': 'API Key',
  'api.key.for': 'API Key for',
  'api.key.saved': 'API key saved',
  'api.key.source': 'API key source',
  'api.key.validated': 'API key validated —',
  'api.timeouts': 'API Timeouts',
  'apply.hotkey.preset': 'Apply Hotkey Preset:',
  'applying.fixes': 'Applying fixes…',
  'approve.run': 'Approve & Run',
  'approve.workflow': 'Approve Workflow',
  'are.never.overridable': 'are never overridable.',
  'args.comma.separated': 'Args (comma-separated)',
  'args.space.separated': 'Args (space-separated)',
  'as.your.cloud.task': 'as your cloud task?',
  'ask.for.code.help.or.analysis': 'Ask for code help or analysis',
  'ask.the.agent.about.this.change': 'Ask the agent about this change',
  'assisted.by.trailer': 'Assisted-by trailer',
  'attach.to.terminal': 'Attach to terminal',
  'audit.log.directory': 'Audit log directory',
  auto: 'Auto',
  'auto.approve.every.file.under.this.folder.fo':
    'Auto-approve every file under this folder for the rest of this session',
  'auto.detect': 'Auto-detect',
  'auto.discover.servers': 'Auto-discover servers',
  'auto.entry.name': 'Auto ({name})',
  'auto.execute.detected.commands': 'Auto-execute detected commands',
  'auto.start.servers': 'Auto-start servers',
  'auto.the.platform.chooses.the.model': 'Auto: the platform chooses the model',
  'auto.update.is.not.available.in.this.environ': 'Auto-update is not available in this environment.',
  'automation.tabs': 'Automation tabs',
  automations: 'Automations',
  'available.models': 'Available models',
  'available.responses': 'Available responses',
  'back.to.history': 'Back to history',
  'back.to.project': 'Back to project',
  'backend.ready': 'Backend ready',
  'background.tasks': 'Background tasks',
  'background.tasks.2': 'Background Tasks',
  backup: 'Backup',
  'base.reference.optional': 'Base Reference (optional)',
  bearer: 'Bearer ...',
  'best.for.simple.tasks.edits.and.offline.work': '⚠ Best for simple tasks, edits, and offline work',
  'billing.type': 'Billing Type',
  'binary.path': 'Binary path',
  'blank.no.starter': 'Blank (no starter)',
  'blocked.by.browser': 'Blocked by browser',
  'boundary.trailing.only': 'Boundary (trailing only)',
  'branch.name': 'Branch Name',
  'brew.install.gopls': 'brew install gopls',
  'browse.commits.and.file.history': 'Browse commits and file history',
  'browser.limitation.reached': 'Browser limitation reached',
  'bump.this.session.to.permissive.no.more.high':
    "Bump this session to 'permissive' — no more high-risk prompts until restart",
  'bumps.this.session.to.the': 'bumps this session to the',
  cancel: 'Cancel',
  'cancel.update.installation': 'Cancel update installation',
  'case.sensitive': 'Case sensitive',
  'change.provider': 'Change provider',
  'change.provider.model.or.api.key.via.guided': 'Change provider, model, or API key via guided setup',
  'chat.messages': 'Chat messages',
  'check.for.updates': 'Check for updates',
  'checked.out': 'Checked out',
  'checked.out.2': 'Checked out!',
  'checking.for.updates': 'Checking for updates...',
  'checking.out': 'Checking out…',
  'checkout.failed': 'Checkout failed',
  'choose.a.model': 'Choose a model',
  'chunk.timeout.s': 'Chunk timeout (s)',
  clear: 'Clear',
  'clear.conversation': 'Clear conversation',
  'clear.excludes': 'Clear excludes',
  'clear.filter': 'Clear filter',
  'clear.filter.esc': 'Clear filter (Esc)',
  'clear.override.and.revert.to.inherited.value': 'Clear override and revert to inherited value',
  'clear.search': 'Clear search',
  'clear.terminal': 'Clear terminal',
  'clear.the.messages.in.name': 'Clear the messages in "{name}"?',
  'click.again.to.confirm.deletion': 'Click again to confirm deletion',
  'click.an.option.to.submit': 'Click an option to submit',
  'click.to.change.whitespace.rendering.none.bounda': 'Click to change whitespace rendering (none → boundary → all)',
  'clone.from.github': 'Clone from GitHub',
  'cloning.repo.and.preparing.shell': 'Cloning repo and preparing shell',
  close: 'Close',
  'close.all.chat.sessions.except.the.active.one': 'Close all chat sessions except the active one?',
  'close.all.chats': 'Close All Chats',
  'close.all.editors': 'Close All Editors',
  'close.all.tabs': 'Close All Tabs',
  'close.dialog': 'Close dialog',
  'close.diff': 'Close diff',
  'close.editor': 'Close editor',
  'close.editor.2': 'Close Editor',
  'close.keyboard.shortcuts': 'Close keyboard shortcuts',
  'close.markdown.preview': 'Close markdown preview',
  'close.mockup': 'Close mockup',
  'close.other.editors': 'Close Other Editors',
  'close.other.tabs': 'Close other tabs',
  'close.other.tabs.in.split': 'Close other tabs in split',
  'close.pane': 'Close pane',
  'close.pinned.chat': 'Close pinned chat',
  'close.search': 'Close search',
  'close.sidebar': 'Close sidebar',
  'close.tool.details': 'Close tool details',
  'close.without.saving': 'Close without saving',
  code: 'Code',
  'code.completions': 'Code Completions',
  'code.review': 'Code Review',
  'collapse.all': 'Collapse All',
  'collapse.panel': 'Collapse panel',
  'collapse.pool': 'Collapse pool',
  'collapse.sidebar': 'Collapse sidebar',
  'collapse.task.list': 'Collapse task list',
  'collapse.terminal': 'Collapse terminal',
  'collapse.unchanged': 'Collapse Unchanged',
  'collapse.unchanged.regions': 'Collapse unchanged regions',
  'column.and': 'column and',
  'command.output.stream': 'Command output stream',
  'command.palette': 'Command Palette…',
  'command.policies': 'Command Policies',
  'commit.message': 'Commit message',
  'commit.message.generation': 'Commit Message Generation',
  'commit.review': 'Commit & Review',
  'compaction.ceiling.tokens': 'Compaction ceiling (tokens)',
  'compaction.keeps.share': 'Compaction keeps (share)',
  'computer.use': 'Computer Use',
  'computer.use.gives.the.ai.direct': 'Computer Use gives the AI direct',
  confirm: 'Confirm',
  'confirm.action': 'Confirm Action',
  'confirm.running.a.cloud.task': 'Confirm running a cloud task',
  'confirm.running.this.command.on.another.mach': 'Confirm running this command on another machine',
  'connected.successfully': 'Connected successfully',
  'connection.state': 'Connection state',
  'context.display': 'Context & Display',
  'context.engine': 'Context Engine',
  'context.mode': 'Context mode',
  'context.usage': 'Context usage',
  conversation: 'Conversation',
  'conversation.history': 'Conversation history',
  conversations: 'Conversations',
  copied: 'Copied!',
  copy: 'Copy',
  'copy.absolute.path': 'Copy absolute path',
  'copy.active.file.path.absolute': 'Copy Active File Path (Absolute)',
  'copy.active.file.path.relative': 'Copy Active File Path (Relative)',
  'copy.commit.message': 'Copy commit message',
  'copy.diff': 'Copy diff',
  'copy.failed': 'Copy failed',
  'copy.file.path': 'Copy file path',
  'copy.line.text': 'Copy line text',
  'copy.link': 'Copy Link',
  'copy.on.select': 'Copy on select',
  'copy.relative.path': 'Copy relative path',
  'cost.control': 'Cost Control',
  'couldn.t.clone.repository': "Couldn't clone repository",
  'create.a.worktree.to.run.isolated.chats.for': 'Create a worktree to run isolated chats for scoped feature work.',
  'create.branch': 'Create branch',
  'create.git.worktree': 'Create Git Worktree',
  'create.pull.request': 'Create pull request',
  'creates.a.github.repository.in.your.account': 'Creates a GitHub repository in your account and opens it here.',
  'creating.chat': 'Creating chat',
  credential: 'Credential:',
  'credential.already.configured.for.this.provi': 'Credential already configured for this provider.',
  'credential.deleted': 'Credential deleted',
  'credential.is.configured': 'Credential is configured',
  'credential.is.not.configured': 'Credential is not configured',
  credentials: 'Credentials',
  'credentials.2': 'Credentials —',
  'credentials.already.configured': 'Credentials already configured',
  'credentials.saved': 'Credentials saved',
  'current.branch': 'Current branch',
  'current.provider': 'Current Provider',
  'customize.your.editor': 'Customize your editor',
  cut: 'Cut',
  'cycle.indent.size': 'Cycle Indent Size',
  'cycle.whitespace.rendering': 'Cycle Whitespace Rendering',
  'default.action': 'Default action',
  'default.model': 'default model',
  'default.model.2': 'Default Model',
  'default.provider': 'default provider',
  'default.subagent': 'Default Subagent',
  'defer.update.installation': 'Defer update installation',
  delete: 'Delete',
  'delete.chat': 'Delete Chat',
  'delete.chat.and.worktree': 'Delete Chat and Worktree',
  'delete.conversation': 'Delete conversation',
  'delete.credential': 'Delete credential',
  'delete.custom.provider': 'Delete custom provider',
  'delete.name.and.its.messages': 'Delete "{name}" and its messages?',
  'delete.provider': 'Delete provider',
  'delete.server': 'Delete server',
  'delete.stored.credential': 'Delete stored credential',
  'denied.commands': 'Denied commands',
  'denied.paths': 'Denied paths',
  'deploy.history': 'Deploy history',
  'deploy.status': 'Deploy status',
  'deselect.all.items': 'Deselect all items',
  'desktop.notifications': 'Desktop Notifications',
  'detailed.guidance': 'Detailed guidance',
  'dev.space.status': 'Dev space status',
  'dev.spaces.unavailable': 'Dev spaces unavailable',
  'disable.update.check': 'Disable update check',
  'discard.file.changes': 'Discard file changes',
  'discard.your.edits.and.restore.the.diff.view': 'Discard your edits and restore the diff view',
  'disconnected.from.sprout': 'Disconnected from sprout',
  dismiss: 'Dismiss',
  'dismiss.busy.notice': 'Dismiss busy notice',
  'dismiss.command.output': 'Dismiss command output',
  'dismiss.sync.status': 'Dismiss sync status',
  'dismiss.this.summary': 'Dismiss this summary',
  'dismiss.update.notification': 'Dismiss update notification',
  'dismiss.welcome.tab': 'Dismiss welcome tab',
  'document.outline': 'Document outline',
  documentation: 'Documentation',
  'download.canceled': 'Download canceled',
  'download.every.saved.conversation.in.this.pr':
    'Download every saved conversation in this project folder as Markdown',
  'download.failed': 'Download failed',
  'download.this.conversation.as.markdown.html': 'Download this conversation as Markdown, HTML, or JSON',
  'download.visible.logs.as.json': 'Download visible logs as JSON',
  'download.visible.logs.as.text': 'Download visible logs as text',
  'downloading.click.to.cancel': 'Downloading — click to cancel',
  'downloading.update': 'Downloading update:',
  'drag.to.resize': 'Drag to resize',
  'drag.to.resize.terminal': 'Drag to resize terminal',
  'drop.files.to.open': 'Drop files to open',
  'e.g.focus.only.on.the.error.handling.issues':
    'E.g. Focus only on the error handling issues, skip the naming suggestions...',
  'each.row.shows.where.its.persona.came.from': '. Each row shows where its persona came from.',
  edit: 'Edit',
  'edit.api.key': 'Edit API key',
  'edit.keyboard.shortcuts': 'Edit Keyboard Shortcuts',
  'edit.provider': 'Edit provider',
  'edit.server': 'Edit server',
  'edit.your.bindings': 'Edit your bindings',
  editor: 'Editor',
  'editor.display.preferences.this.session.only': 'Editor display preferences (this session only)',
  'editor.preferences.not.available': 'Editor preferences not available',
  'editor.reset.zoom': 'Editor: Reset Zoom',
  'editor.zoom.in': 'Editor: Zoom In',
  'editor.zoom.out': 'Editor: Zoom Out',
  'elements.with.the.shared.collapsible.primiti': 'elements with the shared Collapsible primitive.',
  'enable.auto.resume': 'Enable auto-resume',
  'enable.desktop.notifications': 'Enable desktop notifications',
  'enter.api.key': 'Enter API key',
  'enter.model.name': 'Enter model name',
  'enter.new.api.key': 'Enter new API key',
  'enter.password': 'Enter password',
  'enter.to.submit.shift.enter.for.newline': 'Enter to submit · Shift+Enter for newline',
  'environment.variable': 'Environment variable',
  'environment.variable.name': 'Environment variable name',
  'environment.variables': 'Environment Variables',
  error: 'Error',
  'error.details': 'Error Details',
  'error.in.name': 'Error in {name}',
  'every.file.changed.in.this.turn.and.every.la': 'every file changed in this turn AND every later turn',
  excluding: 'Excluding:',
  exited: 'Exited',
  'expand.all': 'Expand All',
  'expand.panel': 'Expand panel',
  'expand.pool': 'Expand pool',
  'expand.sidebar': 'Expand sidebar',
  'expand.task.list': 'Expand task list',
  'expand.terminal': 'Expand terminal',
  'expand.unchanged.regions': 'Expand unchanged regions',
  experimental: 'Experimental.',
  'export.all': 'Export all',
  'export.diagnostics': 'Export Diagnostics',
  'export.this.conversation': 'Export this conversation',
  exporting: 'Exporting…',
  'external.paths': 'External paths',
  'extra.large': 'Extra Large',
  'failed.to.add.key.to.pool': 'Failed to add key to pool',
  'failed.to.defer.update': 'Failed to defer update',
  'failed.to.delete.credential': 'Failed to delete credential',
  'failed.to.load.credentials': 'Failed to load credentials',
  'failed.to.load.key.pool': 'Failed to load key pool',
  'failed.to.remove.key.from.pool': 'Failed to remove key from pool',
  'failed.to.save.api.key': 'Failed to save API key',
  file: 'File',
  'file.browse.error': 'File Browse Error',
  'file.browser': 'File Browser',
  'file.changed.externally': 'File Changed Externally',
  'file.changed.on.disk.click.to.reload.from.di': 'File changed on disk — click to reload from disk',
  'file.deleted': 'File Deleted',
  'file.deleted.with.unsaved.changes': 'File Deleted with Unsaved Changes',
  'file.drop.zone.active': 'File drop zone active',
  files: 'Files',
  'files.loaded.into.the.browser': 'Files loaded into the browser',
  'files.to.stage.for.commit': 'Files to stage for commit',
  'filter.by.path': 'Filter by path…',
  'filter.changed.files': 'Filter changed files',
  'filter.changed.files.by.path': 'Filter changed files by path',
  'filter.commits': 'Filter commits',
  'filter.custom.providers': 'Filter custom providers',
  'filter.language.servers': 'Filter language servers',
  'filter.languages': 'Filter languages...',
  'filter.models': 'Filter models',
  'filter.models.2': 'Filter models…',
  'filter.repositories': 'Filter repositories',
  'filter.repositories.2': 'Filter repositories…',
  'filter.settings': 'Filter settings',
  'filter.settings.ctrl.k': 'Filter settings… (⌘/Ctrl+K)',
  'filter.skills': 'Filter skills',
  'filter.symbols': 'Filter symbols',
  'filter.symbols.2': 'Filter symbols...',
  find: 'Find',
  'find.all.references': 'Find All References',
  'find.and.replace': 'Find and Replace',
  'fit.to.window': 'Fit to window',
  'fix.result': 'Fix result',
  'fix.session': 'Fix session',
  'fix.workflow.logs': 'Fix workflow logs',
  'fix.workflow.metadata': 'Fix workflow metadata',
  'flag.value': '--flag value',
  'focus.editor.split.1': 'Focus Editor Split 1',
  'focus.editor.split.2': 'Focus Editor Split 2',
  'focus.editor.split.3': 'Focus Editor Split 3',
  'focus.editor.split.4': 'Focus Editor Split 4',
  'focus.editor.split.5': 'Focus Editor Split 5',
  'focus.editor.split.6': 'Focus Editor Split 6',
  'focus.next.tab': 'Focus Next Tab',
  'focus.previous.tab': 'Focus Previous Tab',
  'focus.tab.1': 'Focus tab 1',
  'focus.tab.2': 'Focus tab 2',
  'focus.tab.3': 'Focus tab 3',
  'focus.tab.4': 'Focus tab 4',
  'focus.tab.5': 'Focus tab 5',
  'focus.tab.6': 'Focus tab 6',
  'focus.tab.7': 'Focus tab 7',
  'focus.tab.8': 'Focus tab 8',
  'focus.tab.9': 'Focus tab 9',
  'font.size': 'Font size',
  'fork.from.here': 'Fork from here',
  'format.document': 'Format document',
  'format.document.2': 'Format Document',
  'format.document.shift.alt.f': 'Format document (Shift+Alt+F)',
  'format.model.name.context.size.separated.by': 'Format: model_name:context_size, separated by commas',
  'full.default': 'Full (default)',
  general: 'General',
  'generate.commit.message': 'Generate commit message',
  'git.push': 'git push*',
  'git.safety': 'Git Safety',
  'global.infrastructure.config.config.sprout': 'Global infrastructure config (~/.config/sprout)',
  'global.saved.in.config.sprout.applies.everyw': 'Global — saved in ~/.config/sprout, applies everywhere.',
  'go.to.file': 'Go to File...',
  'go.to.symbol.in.file': 'Go to Symbol in File',
  'go.to.symbol.in.workspace': 'Go to Symbol in Workspace',
  'go.typescript.python': 'go, typescript, python…',
  'heartbeat.seconds': 'Heartbeat (seconds)',
  help: 'Help',
  'hide.other.providers': 'Hide other providers',
  'hide.replace': 'Hide replace',
  'high.priority': 'High priority',
  'history.scope': 'History scope',
  home: 'Home',
  'home.dashboard.tasks.account': 'Home — dashboard, tasks, account',
  'hotkeys.updated': 'Hotkeys updated',
  'how.the.agent.behaves.this.session': 'How the agent behaves this session',
  'http.remote.url': 'http — remote URL',
  'import.failed': 'Import failed',
  'import.vscode.theme': 'Import VSCode theme',
  'in.the.app.is.the': 'in the app is the',
  info: 'Info',
  inherit: '— inherit —',
  'initial.run': 'Initial run',
  'inlay.hints': 'Inlay hints',
  'input.required': 'Input required',
  install: 'Install',
  'install.hint': 'Install hint',
  'install.name.offline.access': 'Install {name} for offline access and a native app experience.',
  'install.new.skill': 'Install new skill',
  'install.update.now': 'Install update now',
  'installing.update': 'Installing Update',
  'instructions.here.will.guide.the.fix.alongsi':
    'Instructions here will guide the fix alongside the selected review items.',
  'internal.server.error': 'Internal server error',
  'invalid.repository': 'Invalid repository',
  'key.added.to.pool': 'Key added to pool',
  'key.removed.from.pool': 'Key removed from pool',
  'keyboard.shortcuts': 'Keyboard Shortcuts',
  'kill.task': 'Kill task',
  'language.ids.comma.separated': 'Language IDs (comma-separated)',
  'language.servers': 'Language Servers',
  languages: 'Languages:',
  'last.1.day': 'Last 1 day',
  'last.30.days': 'Last 30 days',
  'last.7.days': 'Last 7 days',
  'last.deploy': 'Last deploy',
  'learn.how.to.use.sprout': 'Learn how to use sprout',
  'leave.empty.to.keep.current': 'Leave empty to keep current',
  'leave.empty.to.use.default.model': 'Leave empty to use default model',
  list: 'List',
  'live.url': 'Live URL',
  'live.version': 'Live version',
  'load.more.commits': 'Load more commits',
  loading: 'Loading...',
  'loading.2': 'Loading…',
  'loading.available.models': 'Loading available models...',
  'loading.commit.details': 'Loading commit details…',
  'loading.commit.history': 'Loading commit history…',
  'loading.credentials': 'Loading credentials',
  'loading.credentials.2': 'Loading credentials…',
  'loading.credentials.3': 'Loading credentials...',
  'loading.diff': 'Loading diff…',
  'loading.file': 'Loading file',
  'loading.files': 'Loading files',
  'loading.files.2': 'Loading files...',
  'loading.models': 'Loading models…',
  'loading.provider.info': 'Loading provider info',
  'loading.provider.info.2': 'Loading provider info...',
  'loading.provider.options': 'Loading provider options',
  'loading.provider.options.2': 'Loading provider options...',
  'loading.providers': 'Loading providers...',
  'loading.repositories': 'Loading repositories…',
  'loading.sessions': 'Loading sessions...',
  'loading.settings': 'Loading settings',
  'loading.settings.2.2': 'Loading settings...',
  'loading.tasks': 'Loading tasks...',
  'loading.workflows': 'Loading workflows...',
  'loading.worktrees': 'Loading worktrees…',
  'loading.worktrees.2': 'Loading worktrees...',
  'local.llm': 'Local LLM',
  'location.switcher': 'Location switcher',
  logs: 'Logs',
  'logs.are.written.to': 'Logs are written to ',
  'low.context': 'Low context',
  'low.priority': 'Low priority',
  'manage.credentials': 'Manage credentials',
  'match.case': 'Match case',
  'match.case.aa': 'Match case (Aa)',
  'max.context.tokens': 'Max context tokens',
  'max.risk.level': 'Max risk level',
  'maximum.parallel.subagents': 'Maximum parallel subagents',
  'mcp.configuration': 'MCP Configuration',
  'mcp.servers': 'MCP Servers',
  'medium.priority': 'Medium priority',
  model: 'Model:',
  'model.downloaded.and.ready': '✓ Model downloaded and ready',
  'model.optional': 'Model (optional)',
  'model.selection.required': 'Model selection required',
  modifies: 'Modifies:',
  'more.options': 'More options',
  'move.down': 'Move down',
  'move.to.split': 'Move to split',
  'move.up': 'Move up',
  'navigate.enter.select.esc.close': '↑↓ Navigate · Enter Select · Esc Close',
  navigation: 'Navigation',
  new: 'New',
  'new.chat': 'New chat',
  'new.chat.2': 'New Chat',
  'new.chat.in.worktree': 'New chat in worktree',
  'new.chat.in.worktree.2': 'New Chat in Worktree',
  'new.conversation': 'New conversation',
  'new.file': 'New File',
  'new.name.for.this.conversation': 'New name for this conversation:',
  'new.project': 'New project',
  'new.project.2': 'New project…',
  'new.terminal': 'New Terminal',
  'new.terminal.session': 'New terminal session',
  'newest.commit': 'Newest commit',
  'next.match': 'Next match',
  'next.older.commit': 'Next (older) commit',
  'next.step': 'Next Step',
  'next.tab': 'Next tab',
  'no.api.key.no.network.zero.cost': '✓ No API key, no network, zero cost',
  'no.automation.workflows.available': 'No automation workflows available',
  'no.background.tasks.running': 'No background tasks running',
  'no.branch': 'no branch',
  'no.changes': 'No changes',
  'no.commits.found': 'No commits found',
  'no.commits.match': 'No commits match “',
  'no.credential.configured.save.a.key.first': 'No credential configured - save a key first',
  'no.custom.providers.configured': 'No custom providers configured',
  'no.files.changed.in.this.commit': 'No files changed in this commit',
  'no.git.in.browser.mode.use.repo.import.inste': 'No git in browser mode — use repo import instead.',
  'no.git.repository': 'No git repository',
  'no.git.worktrees.found': 'No git worktrees found.',
  'no.image.loaded': 'No image loaded',
  'no.instances.available': 'No instances available',
  'no.language.server.overrides': 'No language server overrides',
  'no.limit': 'No limit',
  'no.logs.yet': 'No logs yet',
  'no.matching.conversations': 'No matching conversations',
  'no.matching.languages': 'No matching languages',
  'no.matching.models': 'No matching models',
  'no.matching.symbols': 'No matching symbols',
  'no.mcp.servers.configured': 'No MCP servers configured',
  'no.mockup.yet': 'No mockup yet',
  'no.model.downloaded.yet': '⚠ No model downloaded yet.',
  'no.models.available': 'No models available',
  'no.models.loaded': 'No models loaded',
  'no.open.tabs': 'No open tabs',
  'no.output.captured': 'No output captured',
  'no.personas.available': 'No personas available',
  'no.project.folder': 'No project folder',
  'no.providers.available': 'No providers available',
  'no.providers.in.priority.list': 'No providers in priority list',
  'no.providers.match': 'No providers match “',
  'no.providers.with.credentials.configured': 'No providers with credentials configured',
  'no.query': 'No query',
  'no.recent.project.folders.yet': 'No recent project folders yet',
  'no.recent.projects': 'No recent projects',
  'no.recent.sessions': 'No recent sessions',
  'no.references.found': 'No references found',
  'no.repositories.match': 'No repositories match “',
  'no.repository': 'No repository',
  'no.results.found': 'No results found',
  'no.review.generated.yet': 'No review generated yet.',
  'no.rules.yet': 'No rules yet.',
  'no.saved.conversations.in.this.project.folde': 'No saved conversations in this project folder yet.',
  'no.saved.conversations.in.this.project.folde.2': 'No saved conversations in this project folder yet',
  'no.servers.match': 'No servers match “',
  'no.sessions.running': 'No sessions running',
  'no.settings.match': 'No settings match “{query}”',
  'no.shortcuts.configured.yet': 'No shortcuts configured yet.',
  'no.skills.configured': 'No skills configured',
  'no.skills.installed.yet': 'No skills installed yet.',
  'no.stored.credential.to.delete': 'No stored credential to delete',
  'no.sub.folders.here': 'No sub-folders here',
  'no.symbols.found': 'No symbols found',
  'no.textual.changes': 'No textual changes',
  'no.tracked.changes.in.this.time.window': 'No tracked changes in this time window.',
  'not.asked.yet': 'Not asked yet',
  'not.configured': 'Not configured',
  'not.downloaded.yet': 'Not downloaded yet',
  'not.recommended': 'Not recommended',
  'nothing.to.commit.edit.a.file.to.get.started': 'Nothing to commit. Edit a file to get started.',
  'now.sits.inside.the': 'now sits inside the',
  'offline.mode': 'Offline mode',
  'oldest.commit': 'Oldest commit',
  'on.boot': 'on boot',
  'open.a.file': 'Open a file',
  'open.a.file.or.tab': 'Open a file or tab',
  'open.a.repository': 'Open a repository',
  'open.a.repository.2': 'Open a repository…',
  'open.command.palette': 'Open Command Palette',
  'open.file': 'Open file',
  'open.file.2': 'Open File…',
  'open.in.file.list': 'Open in file list',
  'open.live.preview.svg.html': 'Open Live Preview (SVG / HTML)',
  'open.log.folder': 'Open log folder',
  'open.navigation': 'Open navigation',
  'open.provider.setup': 'Open provider setup',
  'open.terminal': 'Open Terminal',
  'open.this.deploy': 'Open this deploy',
  'optional.description': 'Optional description…',
  'optional.heartbeat.interval.in.seconds': 'Optional — heartbeat interval in seconds',
  'optional.max.spend.cap.in.usd': 'Optional — max spend cap in USD',
  'or.accept.a': ', or accept a',
  'original.content.not.captured': 'Original content not captured',
  'original.content.was.pruned.or.not.captured': 'Original content was pruned or not captured — cannot revert',
  'original.reply': 'Original reply',
  'output.verbosity': 'Output verbosity',
  'overall.timeout.s': 'Overall timeout (s)',
  'override.inherited.value.with.a.custom.selec': 'Override inherited value with a custom selection',
  'parallel.subagents': 'Parallel Subagents',
  'password.required': 'Password required',
  paste: 'Paste',
  'paste.api.key': 'Paste API key',
  'paste.the.credential': 'Paste the credential',
  'paste.the.value.it.is.stored.securely.never':
    'Paste the value — it is stored securely, never shown or sent to the model',
  'pattern.rules': 'Pattern rules',
  'permission.status': 'Permission status',
  'persist.this.exact.command.to.your.allowlist':
    "Persist this exact command to your allowlist so it won't prompt again",
  'pick.a.starter.skill': '— pick a starter skill —',
  'pin.tab': 'Pin tab',
  'please.enter.a.key.value': 'Please enter a key value',
  'please.enter.an.api.key': 'Please enter an API key',
  'please.select.a.different.model.to': '. Please select a different model to',
  'plugin.panels': 'Plugin panels',
  preferences: 'Preferences',
  'preparing.diff': 'Preparing diff…',
  'preparing.diff.view': 'Preparing diff view',
  'press.primary.p.to.search.and.open.files': 'Press {primary}+P to search and open files',
  'preview.features.use.at.your.own.risk': 'Preview features — use at your own risk',
  'preview.only': 'Preview only',
  'previous.match': 'Previous match',
  'previous.newer.commit': 'Previous (newer) commit',
  'previous.tab': 'Previous tab',
  'primary.agent': 'Primary agent',
  'primitive.the.legacy': 'primitive. The legacy',
  'private.repository': 'Private repository',
  'pro.tip': 'Pro tip:',
  'processing.request': 'Processing request',
  'project.folder': 'Project folder',
  'project.folder.allowlist': 'Project folder allowlist',
  'project.folder.scoped.saved.in.this.project.fold': 'Project-folder-scoped — saved in this project folder.',
  'project.folder.security.policy': 'Project folder security policy',
  'project.home': 'Project home',
  projects: 'Projects',
  provider: 'Provider:',
  'provider.model': 'Provider & Model',
  'provider.optional': 'Provider (optional)',
  'provider.priority': 'Provider Priority',
  'pull.from.upstream': 'Pull from upstream',
  'push.to.upstream': 'Push to upstream',
  'quantized.models.use.2.20.gb.of.disk.space.d': '. Quantized models use ~2–20 GB of disk space depending on',
  'query.completed': 'Query completed',
  'quick.actions': 'Quick Actions',
  'reasoning.effort': 'Reasoning effort',
  'recent.project.folders': 'Recent project folders',
  redo: 'Redo',
  'reference.counts': 'Reference counts',
  refresh: 'Refresh',
  'refresh.background.tasks': 'Refresh background tasks',
  'refresh.git.status': 'Refresh git status',
  'refresh.project.folder.data': 'Refresh project folder data',
  'refresh.system.prompt.on.model.change': 'Refresh system prompt on model change',
  'refresh.what.changed': 'Refresh what changed',
  'refresh.worktrees': 'Refresh worktrees',
  'reload.from.disk': 'Reload from disk',
  'reload.page': 'Reload Page',
  'reloaded.from.disk': 'Reloaded from disk',
  'remove.from.priority.list': 'Remove from priority list',
  'remove.header': 'Remove header',
  'remove.imported.theme': 'Remove imported theme',
  'remove.key': 'Remove key',
  'remove.override': 'Remove override',
  'remove.rule': 'Remove rule',
  'remove.this.imported.theme': 'Remove this imported theme',
  'remove.worktree': 'Remove worktree',
  rename: 'Rename',
  'rename.conversation': 'Rename conversation',
  'render.whitespace': 'Render whitespace',
  replace: 'Replace...',
  'replace.all': 'Replace all',
  'replace.failed': 'Replace failed',
  'replace.with': 'Replace with',
  'report.issue': 'Report Issue',
  'repository.name': 'Repository name',
  'repository.to.open': 'Repository to open',
  'repository.to.open.github.owner.name.or.a.github':
    'Repository to open (GitHub owner/name, or a GitHub, GitLab or Bitbucket URL):',
  'reset.saved.layout': 'Reset Saved Layout',
  'reset.to.default': 'Reset to default',
  'resize.outline': 'Resize outline',
  'resize.sidebar': 'Resize sidebar',
  'resize.terminal': 'Resize terminal',
  'resource.directory': 'Resource directory',
  'resource.storage': 'Resource Storage',
  resources: 'Resources',
  'restore.conversation': 'Restore conversation',
  'restore.file': 'Restore file',
  'restore.this.turn.and.all.later.turns': 'Restore this turn and all later turns',
  'restore.this.turn.u2019s.files': 'Restore this turn\\u2019s files',
  'retry.connection': 'Retry connection',
  'reveal.active.file.in.explorer': 'Reveal Active File in Explorer',
  'reveal.tab': 'Reveal tab',
  'revert.all': 'Revert all',
  'revert.all.changes.the.agent.made.this.sessi': 'Revert all changes the agent made this session',
  'revert.failed': 'Revert failed',
  'revert.from.here': 'Revert from here',
  'revert.this.file': 'Revert this file',
  'revert.this.turn': 'Revert this turn',
  'review.carefully': 'Review carefully',
  'review.fix.logs': 'Review fix logs',
  'review.fix.result': 'Review fix result',
  'review.metadata': 'Review metadata',
  'review.summary': 'Review summary',
  'review.warning.metadata': 'Review warning metadata',
  'review.warnings': 'Review warnings',
  'risk.profile': 'Risk profile',
  'rm.rf.sudo.rm': 'rm -rf, sudo rm',
  'role.models': 'Role Models',
  'roll.back': 'Roll back',
  'roll.back.to.the.deploy.before.this.one': 'Roll back to the deploy before this one',
  'rolled.back': 'Rolled back',
  'rows.count': '{count} rows',
  'run.commands.and.shell.scripts': 'Run commands and shell scripts',
  'run.workflow': 'Run Workflow',
  running: 'Running',
  'running.review': 'Running review…',
  'runs.fully.on.device.no.api.key.no.network.r': 'Runs fully on-device — no API key, no network required',
  'runtime.this.browser.session.only.not.persisted': 'Runtime — this browser session only, not persisted to disk.',
  'safe.to.approve': 'Safe to approve',
  save: 'Save',
  'save.all': 'Save All',
  'save.all.files': 'Save all files',
  'save.all.files.2': 'Save All Files',
  'save.current.file': 'Save current file',
  'save.failed': 'Save failed',
  'save.failed.2': 'save failed',
  'save.file': 'Save File',
  'save.to.disk': 'Save to disk',
  saving: 'Saving…',
  'scope.global': 'global',
  'scope.project.folder': 'project folder',
  'scope.runtime': 'runtime',
  'scope.session': 'session',
  'scroll.to.bottom': 'Scroll to bottom',
  search: 'Search',
  'search.2': 'Search...',
  'search.conversations': 'Search conversations',
  'search.conversations.2': 'Search conversations…',
  'search.failed': 'Search failed',
  'search.in.terminal': 'Search in terminal...',
  'search.in.terminal.2': 'Search in terminal',
  'search.options': 'Search options',
  searching: 'Searching...',
  'searching.2': 'Searching…',
  'secret.value': 'secret value',
  'section.agent': 'Agent',
  'section.environment': 'Environment',
  'section.experimental': 'Experimental',
  'security.approval.required': 'Security approval required',
  'security.approval.required.2': 'Security Approval Required',
  'security.concern.detected': 'Security concern detected',
  'select.1.file': 'Select 1 file',
  'select.all': 'Select All',
  'select.all.items.shift.click.a.section.to.select':
    'Select all items (Shift+Click a section to select only that section)',
  'select.at.least.one.file': 'Select at least one file',
  'select.language.mode': 'Select language mode',
  'select.provider.to.add': 'Select provider to add…',
  'selected.count': '{count} selected',
  sending: 'Sending…',
  'server.added': 'Server added',
  'server.already.running': 'Server already running',
  'server.deleted': 'Server deleted',
  'server.id': 'Server ID',
  'server.started': 'Server started',
  'server.updated': 'Server updated',
  'service.unavailable': 'Service unavailable',
  'session.cost': 'Session cost',
  'session.details': 'Session details',
  'session.forked': 'Session forked',
  'session.not.found': 'Session not found',
  'session.scoped.applies.to.this.chat.session.only': 'Session-scoped — applies to this chat session only.',
  'set.up.sprout': 'Set up sprout',
  settings: 'Settings',
  'settings.for.this.project.directory': 'Settings for this project directory',
  'shell.command.detection': 'Shell Command Detection',
  'show.all': 'Show All',
  'show.all.commands': 'Show All Commands',
  'show.details': 'Show details',
  'show.more.files': 'Show more ({count} more files)',
  'show.other.providers': 'Show other providers',
  'show.project.sidebar': 'Show project sidebar',
  'show.replace': 'Show replace',
  'showing.last': 'showing last',
  'showing.last.count': 'showing last {count}',
  'showing.up.to.files': 'Showing up to {count} files. Use git status or command line to see all files.',
  'side.by.side.view': 'Side-by-side view',
  'sidebar.navigation': 'Sidebar navigation',
  'sign.out': 'Sign out',
  'sign.out.failed': 'Sign out failed',
  'signed.in.with.a.stored.token': 'Signed in with a stored token',
  'signing.out': 'Signing out…',
  since: 'Since:',
  'skip.confirmation.prompt': 'Skip confirmation prompt',
  'so.users': 'so users',
  'something.went.wrong': 'Something went wrong',
  'source.control': 'Source control',
  'source.control.isn.t.available': "Source control isn't available",
  'split.editor.horizontal': 'Split Editor Horizontal',
  'split.editor.horizontally': 'Split editor horizontally',
  'split.editor.vertical': 'Split Editor Vertical',
  'split.horizontally': 'Split horizontally',
  'split.terminal.horizontal': 'Split Terminal Horizontal',
  'split.terminal.horizontally': 'Split terminal horizontally',
  'split.terminal.horizontally.2': 'Split Terminal Horizontally',
  'split.terminal.vertical': 'Split Terminal Vertical',
  'split.terminal.vertically': 'Split terminal vertically',
  'split.terminal.vertically.2': 'Split Terminal Vertically',
  'split.vertically': 'Split vertically',
  'sprout.version': 'Sprout version',
  'sprout.will.restart.to.apply.the.update': 'Sprout will restart to apply the update.',
  'stage.file': 'Stage file',
  'stage.files.then.run.review.from.the.git.sid': 'Stage files, then run review from the git sidebar.',
  'start.chat': 'Start Chat',
  starting: 'Starting...',
  'starting.the.editor': 'Starting the editor',
  'stdio.local.command': 'stdio — local command',
  'step.progress': 'Step Progress',
  'still.takes.precedence.when.present': 'still takes precedence when present.',
  'stop.session': 'Stop session',
  stopped: 'Stopped',
  'stored.in.credential.manager': 'Stored in credential manager',
  'sub.sections': '{label} sub-sections',
  'subagent.output': 'Subagent output',
  'subagent.overrides': 'Subagent overrides',
  'subscription.flat.rate.included': 'Subscription (flat-rate, included)',
  'subsection.advanced': 'Advanced',
  'subsection.display': 'Display',
  'subsection.github': 'GitHub',
  'subsection.notifications': 'Notifications',
  'subsection.providers': 'Providers',
  'subsection.security': 'Security',
  'subsection.skills': 'Skills',
  'subsection.subagents': 'Subagents',
  success: 'Success',
  'suggested.prompt': 'Suggested prompt',
  'supports.vision': 'Supports Vision',
  'switch.mode': 'Switch mode',
  'switch.project.folder': 'Switch project folder',
  'switch.to.chat': 'Switch to chat',
  'switch.to.chat.2': 'Switch to Chat',
  'switch.to.editor': 'Switch to editor',
  'switch.to.editor.2': 'Switch to Editor',
  'switch.to.git': 'Switch to Git',
  'switch.to.git.2': 'Switch to git',
  'switch.to.worktree': 'Switch to worktree',
  'switch.worktree': 'Switch worktree?',
  'system.prompt': 'System prompt',
  'tasks.created.by.the.agent.will.appear.here': 'Tasks created by the agent will appear here.',
  terminal: 'Terminal',
  'terminal.console': 'Terminal console',
  'terminal.not.available.in.this.project.folder': 'Terminal not available in this project folder.',
  'test.connection': 'Test connection',
  'test.notification.desktop.notifications.are.work': 'Test notification — desktop notifications are working!',
  'testing.connection': 'Testing connection…',
  'the.browser.terminal.runs.commands.in.a.wasm':
    'The browser terminal runs commands in a WASM sandbox. Process-spawning commands may not work.',
  'the.change.applies.immediately.and.is.saved': '. The change applies immediately and is saved to your',
  'the.files.changed.in.this.turn': 'the files changed in this turn',
  'the.value.is.never.visible.in.the.conversati': '— the value is never visible in the conversation.',
  'theme.pack': 'Theme Pack:',
  thinking: 'Thinking',
  'this.chat.s.usage': "This chat's usage",
  'this.directory.is.empty': 'This directory is empty',
  'this.project.folder.has.no.git.backend': 'This project folder has no git backend.',
  'this.project.folder.is.not.a.git.repository': 'This project folder is not a git repository.',
  'this.will.permanently.delete.the.chat.sessio':
    'This will permanently delete the chat session and remove the git worktree directory from disk. Are you sure?',
  'this.will.permanently.delete.the.chat.sessio.2':
    'This will permanently delete the chat session and its messages. Are you sure?',
  'this.workflow.requires.confirmation.before.i': 'This workflow requires confirmation before it starts.',
  'timed.out': 'timed out',
  'to.make.this.persistent': 'to make this persistent.',
  'to.open.the.command.palette.and.search.for.any.command.or.file':
    'to open the command palette and search for any command or file',
  'toggle.audit.gap.1.migrated': 'toggle. AUDIT-GAP-1: migrated',
  'toggle.file.explorer': 'Toggle File Explorer',
  'toggle.format.on.save': 'Toggle Format on Save',
  'toggle.inlay.hints': 'Toggle Inlay Hints',
  'toggle.linked.scrolling': 'Toggle Linked Scrolling',
  'toggle.markdown.preview': 'Toggle markdown preview',
  'toggle.markdown.preview.2': 'Toggle Markdown Preview',
  'toggle.minimap': 'Toggle Minimap',
  'toggle.pin.tab': 'Toggle Pin Tab',
  'toggle.preview.panel': 'Toggle preview panel',
  'toggle.preview.panel.2': 'Toggle Preview Panel',
  'toggle.reference.counts': 'Toggle Reference Counts',
  'toggle.relative.line.numbers': 'Toggle Relative Line Numbers',
  'toggle.sidebar': 'Toggle Sidebar',
  'toggle.signature.help': 'Toggle Signature Help',
  'toggle.terminal': 'Toggle Terminal',
  'toggle.word.wrap': 'Toggle Word Wrap',
  'tool.output': 'Tool Output',
  'total.tokens': 'Total tokens',
  tree: 'Tree',
  'try.again': 'Try Again',
  'type.a.project.folder.path.and.press.enter': 'Type a project folder path and press Enter',
  'type.to.replace': 'Type to replace',
  'type.your.answer': 'Type your answer',
  'ui.size': 'UI Size:',
  undo: 'Undo',
  'unified.diff': 'Unified diff',
  'unified.view': 'Unified view',
  'unknown.error': 'Unknown error',
  'unpin.tab': 'Unpin tab',
  'unsaved.changes': 'Unsaved changes',
  'unsaved.changes.in': 'You have unsaved changes in:\n{display}\n\nClose all without saving?',
  'unsaved.edits.in.this.diff': 'Unsaved edits in this diff',
  'unstage.file': 'Unstage file',
  untitled: 'Untitled',
  'update.available': 'Update available:',
  'update.cancelled': 'Update Cancelled',
  'update.check': 'Update Check',
  'update.deferred': 'Update Deferred',
  'update.failed': 'Update Failed',
  'update.installation.has.been.cancelled': 'Update installation has been cancelled.',
  'update.installation.is.not.available': 'Update installation is not available',
  'update.will.be.installed.on.next.quit': 'Update will be installed on next quit.',
  'update.will.be.installed.when.you.quit.sprou': 'Update will be installed when you quit Sprout.',
  'upgrade.to.a.dev.space.with.real.compute.per':
    'Upgrade to a dev space with real compute, persistent storage, and git push.',
  'upload.failed': 'Upload failed',
  'usage.billing': 'Usage & billing',
  'use.regex': 'Use regex',
  'use.regular.expression': 'Use regular expression',
  'user.input.required': 'User input required',
  'value.inherited.from.a.higher.scope': 'Value inherited from a higher scope',
  'via.the': 'via the',
  view: 'View',
  'view.diff': 'View diff',
  'view.diff.and': 'view-diff and',
  'view.git.history': 'View Git History',
  'visiblecounts.section.id.visiblecounts.secti': 'visibleCounts[section.id] && visibleCounts[section.id]',
  'vision.model.optional': 'Vision Model (optional)',
  'vs.code': 'VS Code',
  warning: 'Warning',
  'web.search': 'Web search',
  'websocket.disconnected.events.will.resume.on': 'WebSocket disconnected — events will resume on reconnect',
  'what.changed': 'What changed',
  'whole.word': 'Whole word',
  workflows: 'Workflows',
  working: 'Working',
  'working.directory': 'Working directory',
  'working.tree.clean': 'Working tree clean',
  'working.tree.files': 'Working Tree Files',
  'worktree.path': 'Worktree Path',
  'yes.restore': 'Yes, restore',
  'zoom.in': 'Zoom in',
  'zoom.out': 'Zoom out',
});

/** All keys, in declaration order. */
export const COPY_KEYS: readonly CopyKey[] = Object.freeze(Object.keys(DEFAULT_COPY) as CopyKey[]);

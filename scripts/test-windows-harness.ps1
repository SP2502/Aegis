# Safe, platform-independent harness checks. No service/network operation is executed.
$ErrorActionPreference='Stop'
$runner=Join-Path $PSScriptRoot 'windows-dns-check.ps1'
foreach($arguments in @(@(),@('-DisposableVM'))) {
 $rejected=$false
 try { & $runner @arguments } catch {
  if ($_.Exception.Message -notlike '*Both -DisposableVM and -AllowNetworkChanges*') { throw }
  $rejected=$true
 }
 if (!$rejected) { throw 'Missing network-change opt-in was accepted' }
}
$tokens=$null;$errors=$null
$ast=[System.Management.Automation.Language.Parser]::ParseFile($runner,[ref]$tokens,[ref]$errors)
if ($errors.Count) { throw 'Runner parse failed' }
$definition=$ast.FindAll({param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq 'Assert-Restored'},$true)
if ($definition.Count -ne 1) { throw 'Restoration assertion missing' }
. ([scriptblock]::Create($definition[0].Extent.Text))
$before=@([pscustomobject]@{id='vm-adapter';family='IPv4';mode='STATIC';servers=@('192.0.2.1','192.0.2.2')})
Assert-Restored $before $before
foreach($bad in @(
 @([pscustomobject]@{id='vm-adapter';family='IPv4';mode='STATIC';servers=@('192.0.2.2','192.0.2.1')}),
 @([pscustomobject]@{id='vm-adapter';family='IPv4';mode='AUTOMATIC';servers=@('192.0.2.1')}),
 @([pscustomobject]@{id='replacement';family='IPv4';mode='STATIC';servers=@('192.0.2.1','192.0.2.2')})
)) {
 $rejected=$false
 try { Assert-Restored $before $bad } catch { $rejected=$true }
 if (!$rejected) { throw 'Incorrect restoration accepted' }
}
$automatic=@([pscustomobject]@{id='vm-adapter';family='IPv4';mode='AUTOMATIC';servers=@('192.0.2.1')})
$renewed=@([pscustomobject]@{id='vm-adapter';family='IPv4';mode='AUTOMATIC';servers=@('192.0.2.3')})
Assert-Restored $automatic $renewed
Write-Output 'PASS: explicit opt-in refusal; static order, identity, source mode and DHCP-renewal assertions. No native network behavior tested.'

$rebootRunner = Join-Path $PSScriptRoot 'windows-reboot-check.ps1'
$tokens = $null; $errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($rebootRunner, [ref]$tokens, [ref]$errors)
if ($errors.Count) { throw 'Reboot evidence runner parse failed' }
foreach ($name in @('Assert-RebootSnapshot', 'Assert-RebootEvidence')) {
 $definition = $ast.FindAll({ param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq $name }, $true)
 if ($definition.Count -ne 1) { throw "Missing reboot check: $name" }
 . ([scriptblock]::Create($definition[0].Extent.Text))
}
$before = [pscustomobject]@{
 MachineUUID='fixture-vm'; SnapshotReference='fixture-snapshot'; BootAt='2026-11-23T04:00:00Z'
 CapturedAt='2026-11-23T04:45:00Z'; NetworkVerifiedAt='2026-11-23T04:40:00Z'
 ServiceRunning=$true; LocalDNSRunning=$true; NetworkVerified=$true; SystemDNSConfigured=$true
 SystemWideEnforced=$false; NetworkScope='SAMPLED_WINDOWS_DEFAULT_DNS_PATH'
 TransactionID=('1' * 32); DatasetVerified=$true; DatasetVersion=1
 GuardLocked=$true; GuardState='COOLDOWN'; PendingAction='UNINSTALL'
 PolicyVersion=5; CooldownReadyAt='2026-11-23T06:30:00Z'
}
$after = $before.PSObject.Copy()
$after.BootAt='2026-11-23T04:48:00Z'
$after.NetworkVerifiedAt='2026-11-23T04:50:00Z'
$after.CapturedAt='2026-11-23T04:51:00Z'
$after.TransactionID=('2' * 32)
Assert-RebootEvidence $before $after
foreach ($change in @(
 @{BootAt=$before.BootAt}, @{MachineUUID='other-vm'}, @{TransactionID=$before.TransactionID},
 @{NetworkVerifiedAt=$before.NetworkVerifiedAt}, @{NetworkVerified=$false},
 @{SystemWideEnforced=$true}, @{DatasetVerified=$false}, @{GuardLocked=$false},
 @{PendingAction='DISABLE_ADULT_FILTER'}, @{PolicyVersion=6},
 @{CooldownReadyAt='2026-11-23T06:35:00Z'}
)) {
 $invalid = $after.PSObject.Copy()
 foreach ($key in $change.Keys) { $invalid.$key = $change[$key] }
 $rejected = $false
 try { Assert-RebootEvidence $before $invalid } catch { $rejected = $true }
 if (!$rejected) { throw "Invalid reboot evidence accepted: $($change.Keys -join ', ')" }
}
Write-Output 'PASS: new boot, fresh DNS evidence, scope, dataset trust and preserved Guard deadline assertions. No reboot was performed.'

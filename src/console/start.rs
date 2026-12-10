use std::io::Write;

use laravel::console::{Console, command};
use laravel::prelude::*;
use laravel::process::{Output, Process, RunningProcess};
use laravel::task;

/// Run the whole app in one place: migrate the database, then the server and a queue worker
/// together. When either stops, so does the other, so a container restarts as one.
#[command("start", long_running)]
pub async fn start(console: &mut Console) -> laravel::Result<u8> {
    let shutdown = console.trap_shutdown()?;
    let binary = std::env::current_exe()?.to_string_lossy().into_owned();

    Process::new([binary.as_str(), "migrate", "--force"])
        .on_output(forward)
        .run()
        .await?
        .ensure_successful()?;

    let server = run(&binary, "serve")?;
    let worker = run(&binary, "queue:work")?;

    while server.running() && worker.running() && !shutdown.is_requested() {
        task::select! {
            _ = shutdown.wait() => {}
            _ = task::sleep(1.second()) => {}
        }
    }

    let asked = shutdown.is_requested();
    if !asked {
        let stopped = if server.running() { "queue worker" } else { "server" };
        console.error(format!("The {stopped} stopped; stopping."));
    }

    // Shorter than a container runtime's own grace period, which is 30 seconds by default...
    let (server, worker) = task::join!(server.stop(25.seconds()), worker.stop(25.seconds()));
    server?;
    worker?;

    Ok(u8::from(!asked))
}

fn run(binary: &str, command: &str) -> laravel::Result<RunningProcess> {
    let mut process = Process::new([binary, command])
        .forever()
        .quietly()
        .on_output(forward)
        .start()?;
    // The output goes straight to the log, so nothing is left to read later.
    drop(process.chunks());

    Ok(process)
}

fn forward(output: &Output) {
    let _ = std::io::stderr().write_all(output.bytes());
}

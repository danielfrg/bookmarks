//! Archive files on disk: gzipped, under the archives directory, named by a relative slash path
//! such as `12/1700000000000-server-ab12cd.gz`.

use std::fs::{self, File};
use std::io::{self, Read, Write};
use std::path::{Path, PathBuf};

use flate2::Compression;
use flate2::read::GzDecoder;
use flate2::write::GzEncoder;
use laravel::task;

use crate::config::bookmarks::Bookmarks;

/// Gzips `contents` into `name`, through a temporary file so a reader never sees half a file.
pub async fn write(name: &str, contents: Vec<u8>) -> laravel::Result<()> {
    let destination = path(name)?;

    task::spawn_blocking(move || -> io::Result<()> {
        let directory = destination.parent().expect("an archive lives in a directory");
        fs::create_dir_all(directory)?;

        let temporary = destination.with_extension("tmp");
        let mut encoder = GzEncoder::new(File::create(&temporary)?, Compression::default());
        encoder.write_all(&contents)?;
        encoder.finish()?.sync_all()?;

        fs::rename(temporary, destination)
    })
    .await??;

    Ok(())
}

/// The decompressed contents of `name`, or `None` when the file is missing.
pub async fn read(name: &str) -> laravel::Result<Option<Vec<u8>>> {
    let source = path(name)?;

    let contents = task::spawn_blocking(move || -> io::Result<Option<Vec<u8>>> {
        let file = match File::open(source) {
            Ok(file) => file,
            Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
            Err(error) => return Err(error),
        };
        let mut contents = Vec::new();
        GzDecoder::new(file).read_to_end(&mut contents)?;

        Ok(Some(contents))
    })
    .await??;

    Ok(contents)
}

/// Deletes `name`; a missing file is not an error.
pub async fn remove(name: &str) -> laravel::Result<()> {
    let target = path(name)?;

    task::spawn_blocking(move || match fs::remove_file(target) {
        Err(error) if error.kind() != io::ErrorKind::NotFound => Err(error),
        _ => Ok(()),
    })
    .await??;

    Ok(())
}

/// Removes a bookmark's directory once it is empty; it stays when it still holds files.
pub async fn remove_directory(bookmark_id: i64) -> laravel::Result<()> {
    let directory = root().join(bookmark_id.to_string());

    task::spawn_blocking(move || {
        let _ = fs::remove_dir(directory);
    })
    .await?;

    Ok(())
}

fn root() -> PathBuf {
    let config = laravel::config();

    config.section::<Bookmarks>().archives_dir()
}

/// The path of an archive on disk. A name that could leave the archives directory is refused.
fn path(name: &str) -> laravel::Result<PathBuf> {
    let safe = !name.is_empty()
        && !name.contains('\\')
        && !Path::new(name).is_absolute()
        && name
            .split('/')
            .all(|part| !part.is_empty() && part != "." && part != "..");
    if !safe {
        return Err(laravel::Error::msg("invalid archive name"));
    }

    Ok(root().join(name))
}
